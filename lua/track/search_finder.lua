-- An asynchronous Telescope finder for the CLI's whole-document JSON search.
local client = require("track.client")
local editor_view = require("track.editor_view")
local M = {}

-- A short term anywhere in the query determines the CLI's search path.
-- Count code points, including combining marks, as the Go query parser does.
local function body_delay(query)
   local delay = 50
   for term in query:gsub("　", " "):gmatch("%S+") do
      if term ~= "OR" and term ~= "AND" then
         local n = vim.fn.strchars(term)
         if n == 1 then return 300 end
         if n == 2 then delay = 100 end
      end
   end
   return delay
end

local function partial(data)
   return (type(data.read_state) == "table" and data.read_state.partial == true)
      or (type(data.partial) == "table" and #data.partial > 0)
      or (type(data.unavailable) == "table" and #data.unavailable > 0)
end

-- A failed refresh (for example, a rejected title namespace) can leave a
-- readable old database behind. Only offer hits from sources the check
-- could verify. IDs are local to each vault.
local function exclusions(data)
   local blocked = {}
   local function exclude_issues(name, state)
      if type(state) ~= "table" or type(state.issues) ~= "table" then return end
      for _, issue in ipairs(state.issues) do
         if issue.note_id then
            blocked[name] = blocked[name] or {}
            blocked[name][issue.note_id] = true
         end
      end
   end
   exclude_issues("", data.read_state)
   for _, item in ipairs(data.partial or {}) do
      exclude_issues(item.name or "", item.read_state)
   end
   for _, item in ipairs(data.unavailable or {}) do
      blocked[item.name or ""] = true
   end
   return function(result)
      local excluded = blocked[result.vault or ""]
      return excluded == true or (excluded and excluded[result.note_id])
   end
end

function M.new(opts)
   local self = { status = "idle", kind = opts.kind or "page" }
   local generation, session, closed, owned = 0, 0, false, {}
   local timer, cancel_search, cancel_refresh, retry, refresh_partial, excluded

   local function cancel_query()
      generation = generation + 1
      if timer and not timer:is_closing() then timer:close() end
      timer = nil
      if cancel_search then cancel_search(); cancel_search = nil end
      self.status, self.result_count, self.summary, owned = "pending", nil, nil, {}
   end

   function self:close()
      session = session + 1
      closed, self.refreshing = true, false
      cancel_query()
      if cancel_refresh then cancel_refresh(); cancel_refresh = nil end
   end

   -- The check belongs to the picker, independent of keystrokes. Telescope
   -- also attaches mappings on resume, when old entries need revalidation.
   function self:open(on_refresh)
      self:close()
      closed, self.prompt, retry, excluded = false, nil, nil, nil
      self.refreshing, self.refresh_error, refresh_partial = true, nil, false
      local opened = session
      cancel_refresh = client.run_json_async({ "search", "--refresh-only" }, function(data, err)
         if opened ~= session then return end
         cancel_refresh, self.refreshing = nil, false
         local vault
         if type(data) ~= "table" or data.refreshed ~= true then
            self.refresh_error = err or "could not refresh search index"
         else
            vault, refresh_partial = data.active_vault, partial(data)
            if refresh_partial then excluded = exclusions(data) end
         end
         -- An outstanding timer will already query the new index. Otherwise
         -- invalidate provisional results before asking Telescope to replace
         -- its entry manager. Never append a second set to the first one.
         if (self.refresh_error or not timer) and self.prompt then
            cancel_query()
            if not opts.is_current or opts.is_current(self.prompt) then retry = self.prompt end
         end
         on_refresh(vault, retry ~= nil)
      end)
   end

   function self:can_select(prompt)
      return not closed and not self.refreshing and not self.refresh_error and self.status == "ok" and self.prompt == vim.trim(prompt or "")
   end
   function self:owns(entry)
      return entry ~= nil and owned[entry] == true
   end

   local function find(_, prompt, process_result, process_complete)
      if closed then return end
      cancel_query()
      local current, query = generation, vim.trim(prompt or "")
      local repeat_query = retry == query
      retry, self.prompt = nil, query
      local function live() return not closed and current == generation end
      local function finish_error(err)
         -- A cold cache can be absent until the initial check publishes.
         if not self.refreshing then
            self.status = "error"
            if not opts.is_current or opts.is_current(query) then
               vim.notify("track: " .. tostring(err), vim.log.levels.ERROR)
            end
         end
         process_complete()
      end
      if self.refresh_error then
         self.status = "error"
         process_complete()
         return
      end
      if query == "" then
         self.status, self.result_count = "ok", 0
         process_complete()
         return
      end

      local function receive(data, err)
         if not live() then return end
         cancel_search = nil
         if not data then finish_error(err); return end
         if type(data) ~= "table" or data.cached ~= true or not vim.islist(data.results) then
            finish_error("invalid search results")
            return
         end
         local results = {}
         local incomplete = partial(data)
         local skipped = incomplete and exclusions(data)
         for _, result in ipairs(data.results) do
            if type(result) ~= "table" or type(result.path) ~= "string" or result.path == "" then
               finish_error("invalid search result")
               return
            end
            if not ((excluded and excluded(result)) or (skipped and skipped(result))) then
               results[#results + 1] = result
            end
         end
         local aliases = editor_view.preview_aliases()
         for i, result in ipairs(results) do
            local ok, entry = pcall(opts.entry_maker, result, aliases[result.path] or result.path)
            if not ok or not entry then
               finish_error("invalid search entry: " .. tostring(entry))
               return
            end
            entry.index = i
            owned[entry] = true
            if process_result(entry) then return end
         end
         incomplete = refresh_partial or incomplete or data.cache_pending == true
         if incomplete or data.truncated then
            self.summary = { partial = incomplete, truncated = data.truncated == true, count = #results }
         end
         self.status, self.result_count = self.refreshing and "pending" or "ok", #results
         process_complete()
      end
      local function search()
         if not live() then return end
         timer = nil
         if opts.is_current and not opts.is_current(query) then return end
         cancel_search = client.run_json_async({
            "search", "--cached", "--scope", opts.scope, "--query", query, "--limit", tostring(opts.limit or 100),
            "--kind", self.kind,
         }, receive)
      end
      if opts.scope == "body" and not repeat_query then
         timer = vim.defer_fn(search, body_delay(query))
      else
         search()
      end
   end
   return setmetatable(self, { __call = find })
end

return M
