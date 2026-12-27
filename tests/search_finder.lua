local native_vim = vim
package.path = './lua/?.lua;' .. package.path
local scheduled, jobs, notices, timers = {}, {}, {}, {}
vim = {
   trim = function(s) return (s:gsub('^%s+', ''):gsub('%s+$', '')) end,
   fn = {strchars = function(s) return select(2, s:gsub('[^\128-\191]', '')) end},
   schedule = function(cb) scheduled[#scheduled + 1] = cb end,
   defer_fn = function(cb, delay)
      local timer = {cb = cb, delay = delay}
      function timer:close() self.closed = true end
      function timer:is_closing() return self.closed end
      timers[#timers + 1] = timer
      return timer
   end,
   islist = function(t)
      if type(t) ~= 'table' or getmetatable(t) then return false end
      local n = #t
      for k in pairs(t) do if type(k) ~= 'number' or k < 1 or k > n or k % 1 ~= 0 then return false end end
      return true
   end,
   json = {decode = function(data) if type(data) ~= 'table' then error('bad JSON') end return data end},
   notify = function(s) notices[#notices + 1] = s end,
   log = {levels = { ERROR = 3 }},
   system = function(argv, _, callback)
      local job = { argv = argv, callback = callback }
      function job:kill() self.killed = true end
      jobs[#jobs + 1] = job
      return job
   end,
}
-- Neovim's package loader still needs the native API under -u NONE.
if native_vim then setmetatable(vim, { __index = native_vim }) end
package.loaded['track.config'] = { options = {} }
require('track.client').bin = function() return '/path to/track' end
package.loaded['track.editor_view'] = {preview_aliases = function() return {['/2'] = '/alias2'} end}
local finder_mod = require('track.search_finder')

local function exit(job, data, err)
   job.callback({stdout = data or '', stderr = err or '', code = err and 1 or 0, signal = 0})
   while #scheduled > 0 do table.remove(scheduled, 1)() end
end
local function last() return jobs[#jobs] end
local function fire(delay)
   local timer = timers[#timers]
   assert(not timer.closed and timer.delay == delay, 'expected ' .. delay .. 'ms, got ' .. timer.delay)
   timer:close()
   timer.cb()
   return last()
end

local prompt, visible, completions, vault_name = '', {}, 0
local function make(scope)
   return finder_mod.new({
      scope = scope, limit = 42,
      is_current = function(q) return q == vim.trim(prompt) end,
      entry_maker = function(r, p) return {value = r, filename = p} end,
   })
end
local finder = make('body')
local function run(q)
   prompt, visible = q, {}
   finder(q, function(e) visible[#visible+1] = e end, function() completions = completions+1 end)
end
local function open()
   finder:open(function(vault, retry)
      vault_name = vault
      if retry then run(prompt) end
   end)
   assert(last().argv[3] == '--refresh-only' and #last().argv == 3)
   return last()
end
local function ask(q, delay)
   local n = #jobs
   run(q)
   if delay then
      assert(#jobs == n, 'debounced and instant searches must not overlap')
      fire(delay)
   end
   assert(#jobs == n+1)
   local args = last().argv
   assert(args[1] == '/path to/track' and args[2] == 'search' and args[3] == '--cached')
   assert(args[7] == vim.trim(q) and args[9] == '42')
   assert(args[10] == '--kind' and args[11] == 'page')
   return last()
end
local ok, empty = {refreshed = true, active_vault = 'lab'}, {cached = true, results = {}}
local some = {cached = true, results = {{path = '/1'}, {path = '/2'}}}

-- A change in the same main-loop tick as a fired timer must still cancel
-- that timer's scheduled callback. The refresh is independent of the timer.
local refresh = open()
run('字')
local old = timers[#timers]
assert(old.delay == 300)
run('日本')
assert(old.closed and #jobs == 1)
old.cb()
assert(#jobs == 1 and not refresh.killed)
exit(refresh, ok)
assert(#jobs == 1 and vault_name == 'lab', 'no duplicate issue when a timer exists')
exit(fire(100), some)
assert(#jobs == 2 and #visible == 2 and finder:can_select(' 日本 '))
assert(visible[1].filename == '/1' and visible[2].filename == '/alias2' and visible[2].value.path == '/2')
assert(visible[2].index == 2 and finder:owns(visible[2]) and not finder:owns({}))
assert(not finder:can_select('日本語'))
local first = visible[1]
local slow = ask(' A ; $(bad) ', 300)
assert(not finder:owns(first))
local quick = ask('日本語 OR かな', 100)
assert(slow.killed)
exit(slow, some)
assert(#visible == 0 and completions == 1)
exit(quick, empty)
assert(finder:can_select(prompt) and completions == 2)
exit(ask('語句　声', 300), empty)
exit(ask('Python OR 日本語 AND Tokyo', 50), empty)
exit(ask('😀', 300), empty)
exit(ask('日本語 AND 英', 300), empty)
exit(ask('日本語 or abc', 100), empty)
local interrupted = ask('closing', 50)
run('')
exit(interrupted, some)
assert(interrupted.killed and not finder:owns(first) and #visible == 0)

-- No implicit create on an empty provisional result. Retry immediately after
-- refreshing, then permit the true empty result to create a new note.
refresh = open()
exit(ask('missing', 50), {cached = true, cache_pending = true, results = {}})
assert(not finder:can_select(prompt))
local pending = last()
exit(refresh, ok)
assert(last() ~= pending and last().argv[7] == 'missing')
exit(last(), empty)
assert(finder:can_select(prompt) and not finder.summary)
refresh = open()
exit(ask('early', 50), some)
local provisional = visible[1]
assert(#visible == 2 and not finder:can_select('early'))
local newer = ask('newer', 50)
exit(refresh, ok)
assert(newer.killed and not finder:owns(provisional) and last().argv[7] == 'newer')
exit(last(), empty)
exit(newer, some)
assert(finder:can_select('newer') and #visible == 0)
refresh = open()
exit(ask('cold', 50), nil, 'cache is warming')
assert(#notices == 0 and not finder:can_select('cold'))
local before = #jobs
prompt = 'typed before finder'
exit(refresh, ok)
assert(#jobs == before, 'refresh must not retry an obsolete prompt')
exit(ask(prompt, 50), empty)

-- Closing cancels both jobs and pending timers. No callback from the
-- previous picker may publish into a resumed one, even for identical input.
refresh = open()
run('字')
old = timers[#timers]
finder:close(); finder:close()
assert(refresh.killed and old.closed)
local next_refresh = open()
local resumed = ask('字', 300)
old.cb()
exit(refresh, ok)
assert(not resumed.killed and finder.refreshing)
exit(next_refresh, nil, 'cannot refresh')
assert(resumed.killed and finder.status == 'error' and finder.refresh_error:match('cannot refresh'))
assert(not finder:can_select('字'))
refresh = open()
exit(refresh, {refreshed = true, partial = {{name = 'unreachable'}}})
exit(ask('字', 300), some)
assert(finder.summary.partial and finder:can_select('字') and finder:owns(visible[1]))
exit(ask('empty', 50), empty)
assert(finder.summary.partial and #visible == 0, 'refresh-level partial lost on input change')
finder:close()

-- A failed vault can still have an old, readable cache. Never re-enable
-- its rows after the check. The same ID in another vault is independent.
exit(open(), {refreshed=true, unavailable={{name="work"},{name=""}},
   partial={{name="other", read_state={partial=true,issues={{note_id=5}}}}}})
local mixed = {cached=true, results={
   {path="/old", note_id=3, vault="work"}, {path="/unregistered",note_id=4},
   {path="/missing", note_id=5, vault="other"}, {path="/good",note_id=5,vault="home"},
}}
exit(ask("日本", 100), mixed)
assert(finder:can_select(prompt) and finder.summary.partial and finder.result_count == 1)
assert(#visible == 1 and visible[1].index == 1 and visible[1].filename == "/good")
exit(ask("日本語", 50), mixed)
assert(#visible == 1 and finder.summary.partial)
exit(open(), ok)
exit(ask("日本", 100), mixed)
assert(#visible == 4 and not finder.summary)
exit(ask("日本", 100), {cached=true,results={{note_id=1,path="/gone"}},
   read_state={partial=true,issues={{note_id=1}}}})
assert(#visible == 0 and finder.summary.partial)
finder:close()

-- Title search remains instant. CLI errors, malformed JSON responses,
-- and an unavailable vault must not become a successful empty search.
finder = make('title')
exit(open(), ok)
exit(ask('a'), nil, 'failure detail')
assert(finder.status == 'error' and notices[#notices]:match('failure detail'))
for _, invalid in ipairs({'bad JSON', {}, {results={}}, {cached=true},
   {cached=true,results={{title='missing path'}}}, {cached=true,results={wrong='shape'}},
   {cached=true,results=setmetatable({}, {})}}) do
   exit(ask('invalid'), invalid)
   assert(finder.status == 'error' and not finder:can_select('invalid'))
end
exit(ask('mixed'), {cached=true, results=some.results, read_state={partial=true}, truncated=true})
assert(finder:can_select('mixed') and finder.summary.partial and finder.summary.truncated and finder.summary.count == 2)
exit(ask('federated'), {cached=true, results={}, partial={{name='work', read_state={partial=true}}}})
assert(finder.summary.partial and not finder.summary.truncated and finder.result_count == 0)
exit(ask('offline'), {cached=true, results={}, unavailable={{name='offline'}}})
assert(finder.summary.partial)
exit(ask('exact'), empty)
assert(not finder.summary and finder.result_count == 0)
local count = #notices
local stale = ask('obsolete')
prompt = 'changed'
exit(stale, nil, 'stale failure')
assert(#notices == count)
-- Even an uncooperative transport cannot finish an earlier session after resume.
local callbacks = {}
require('track.client').run_json_async = function(_, cb)
   callbacks[#callbacks+1] = cb
   return function() end
end
local published = 0
local function publish() published = published + 1 end
finder:open(publish)
finder:close()
finder:open(publish)
callbacks[1](nil, 'from previous session')
assert(finder.refreshing and published == 0 and not finder.refresh_error)
callbacks[2](ok)
assert(not finder.refreshing and published == 1)
print('async search finder tests passed')
vim = native_vim
