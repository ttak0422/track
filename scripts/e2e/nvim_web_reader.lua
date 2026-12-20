-- Exercise the packaged CLI and actual listener. Stub the two viewer handoffs.
local api = vim.api
local root = vim.fn.tempname()
vim.env.TRACK_VAULT = root
vim.env.TRACK_CONFIG = root .. ".yaml"
vim.env.TRACK_CACHE_DIR = root .. "-cache"
local client = require("track.client")
local function run(args)
   local result, err = client.run_json(args)
   assert(result, err)
   return result
end
local urls, messages, levels = {}, {}, {}
vim.ui.open = function(url) table.insert(urls, url) end
vim.notify = function(message, level)
   table.insert(messages, message)
   levels[#messages] = level
end
local function request(path, method, base)
   return vim.system({ "curl", "--noproxy", "*", "--max-time", "3", "-sf", "-X", method or "GET", (base or urls[1]) .. path }):wait()
end
local ok, err = pcall(function()
   run({ "init" })
   local doc = run({ "new", "--kind", "page", "--title", "Web reader", "--body", "Read only." })
   local config = require("track.config")
   config.setup({ vault_dir = root, web_addr = "127.0.0.1:0" })
   require("track.commands").setup()
   vim.cmd("Track webSplit")
   assert(#messages == 1 and messages[1]:find(":Track web") and #urls == 0)
   assert(levels[1] == vim.log.levels.ERROR)

   local opened, reloaded, reader = {}, 0, nil
   vim.g.nagi = true
   _G.nagi = { tag_chunk = function() error("unexpected tag") end, web = {
      open = function(url)
         table.insert(opened, url)
         reader = api.nvim_create_buf(true, true)
         vim.bo[reader].bufhidden = "hide"
         api.nvim_open_win(reader, true, { split = "right" })
         return reader
      end,
      reload = function(buf)
         assert(buf == reader and vim.fn.bufwinid(buf) ~= -1)
         reloaded = reloaded + 1
      end,
   } }
   config.options.nagi = false
   vim.cmd("Track webSplit")
   assert(#messages == 2 and #opened == 0)
   assert(levels[2] == vim.log.levels.ERROR)
   config.options.nagi = true

   -- Request both views before the listener has announced its port.
   vim.cmd("Track webSplit --root " .. doc.id)
   vim.cmd("Track web")
   assert(vim.wait(15000, function() return #urls == 1 and #opened == 1 end), vim.inspect(messages))
   assert(urls[1]:match("^http://127%.0%.0%.1:%d+$"), urls[1])
   assert(opened[1] == urls[1] and reader == api.nvim_get_current_buf())
   local home = request("/")
   assert(home.code == 0, home.stderr)
   local script = assert(home.stdout:match('src="(/assets/[^"]+%.js)"'), "missing packaged reader script")
   assert(request(script).code == 0)
   local generation = assert(home.stdout:match('__trackData%s*=%s*"([^"]+)"'), "missing data generation")
   assert(request("/data/" .. generation .. "/site.bin").code == 0)
   assert(request("/api/notes").code == 22)
   assert(request("/api/notes", "POST").code == 22)
   assert(vim.fn.readfile(doc.path)[1] == "Read only.")
   vim.cmd("Track web")
   assert(#urls == 2 and urls[1] == urls[2])
   vim.cmd("Track webSplit")
   assert(#opened == 1 and reloaded == 1)
   vim.cmd.close()
   assert(vim.fn.bufwinid(reader) == -1)
   vim.cmd("Track webSplit")
   assert(#opened == 1 and reloaded == 2 and reader == api.nvim_get_current_buf())
   vim.cmd.bdelete()
   vim.cmd("Track webSplit")
   assert(#opened == 2 and opened[2] == urls[1] and #urls == 2)
   vim.cmd("Track webStop")
   assert(not api.nvim_buf_is_valid(reader))
   assert(vim.wait(5000, function() return request("/").code == 7 end), "reader still running")

   -- A failed split must not leave an unclaimed new listener running.
   local failed_url
   nagi.web.open = function(url)
      failed_url = url
      error("no room for a split")
   end
   vim.cmd("Track webSplit")
   assert(vim.wait(15000, function() return #messages == 3 end), vim.inspect(messages))
   assert(messages[3]:find("no room for a split") and #urls == 2)
   assert(vim.wait(5000, function() return request("/", "GET", failed_url).code == 7 end), "failed split left a listener")

   -- A startup failure must not queue a split for a later browser request.
   vim.cmd("Track webSplit --addr 0.0.0.0:0")
   assert(vim.wait(5000, function() return #messages == 4 end) and messages[4]:find("loopback"))
   vim.cmd("Track web")
   assert(vim.wait(15000, function() return #urls == 3 end) and #messages == 4)
end)
require("track.web").stop()
vim.fn.delete(root, "rf")
vim.fn.delete(root .. "-cache", "rf")
assert(ok, err)
print("read-only Web reader OK")
