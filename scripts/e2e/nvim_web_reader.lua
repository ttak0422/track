-- Exercise the packaged CLI and actual listener. Intercept only the browser handoff.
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
local urls = {}
vim.ui.open = function(url) table.insert(urls, url) end
local function request(path, method)
   return vim.system({ "curl", "--noproxy", "*", "--max-time", "3", "-sf", "-X", method or "GET", urls[1] .. path }):wait()
end
local ok, err = pcall(function()
   run({ "init" })
   local doc = run({ "new", "--kind", "page", "--title", "Web reader", "--body", "Read only." })
   require("track.config").setup({ vault_dir = root, web_addr = "127.0.0.1:0" })
   require("track.commands").setup()
   vim.cmd("Track web")
   assert(vim.wait(15000, function() return #urls == 1 end), "reader failed to start")
   assert(urls[1]:match("^http://127%.0%.0%.1:%d+$"), urls[1])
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
   vim.cmd("Track webStop")
   assert(vim.wait(5000, function() return request("/").code == 7 end), "reader still running")
end)
require("track.web").stop()
vim.fn.delete(root, "rf")
vim.fn.delete(root .. "-cache", "rf")
assert(ok, err)
print("read-only Web reader OK")
