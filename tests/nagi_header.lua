-- Real CLI and LSP, with just the native tag drawing replaced by a click recorder.
local api = vim.api
local root = vim.fn.tempname()
vim.fn.mkdir(root, "p")
vim.env.TRACK_VAULT, vim.env.TRACK_CONFIG = root .. "/vault", root .. "/config.yaml"
vim.env.TRACK_EDITOR_VIEW = nil
vim.fn.writefile({ "cache_dir: " .. root .. "/cache" }, vim.env.TRACK_CONFIG)
local client = require("track.client")
local function run(...)
   local result, err = client.run_json({ ... })
   assert(result, err)
   return result
end

local ok, err = xpcall(function()
   run("init")
   local page = run("new", "--kind", "page", "--title", "Decision", "--tag", "work", "--body", "First line")
   local record = run("new", "--kind", "record", "--title", "Evidence", "--tag", "work", "--body", "[[Decision]]")
   local actions, loads = {}, 0
   vim.g.nagi, _G.nagi = true, {}
   function nagi.tag_chunk(opts)
      local key = opts.buf .. ":" .. opts.text
      assert(not actions[key], "duplicate " .. key)
      actions[key] = opts.on_click
      return { " " .. opts.text .. " ", "Comment" }, function() actions[key] = nil end
   end
   local async = client.run_json_async
   client.run_json_async = function(args, ...)
      if args[1] == "meta" then loads = loads + 1 end
      return async(args, ...)
   end
   require("track").setup({ watch_interval_ms = 0 })
   local function open(path)
      vim.cmd.edit(vim.fn.fnameescape(path))
      vim.bo.filetype = "markdown"
      return api.nvim_get_current_buf()
   end
   local function header(buf)
      local marks = api.nvim_buf_get_extmarks(buf, api.nvim_get_namespaces().track_title, 0, -1, { details = true })
      if #marks == 0 then return "" end
      assert(#marks == 1 and marks[1][2] == 0 and marks[1][4].virt_lines_above and not marks[1][4].virt_text)
      local lines = marks[1][4].virt_lines
      assert(#lines == 1, vim.inspect(lines))
      local labels, dates = {}, nil
      for _, chunk in ipairs(lines[1]) do
         local text = vim.trim(chunk[1])
         if chunk[2] == "TrackNoteDates" then
            assert(chunk == lines[1][#lines[1]] and not actions[buf .. ":" .. text])
            dates = text
         elseif text ~= "" then
            table.insert(labels, text)
         end
      end
      return table.concat(labels, " "), dates
   end
   local buf = open(page.path)
   local function badge(name) return actions[buf .. ":" .. name] end
   assert(vim.wait(5000, function() return badge("1 backlink") end))
   assert(loads == 1 and badge("Page") and badge("#work"))
   local statusline = require("track.statusline")
   local data = statusline.get()
   assert(data.title == "Decision" and data.backlinks == 1 and data.words == 2 and data.tags == 1)
   local labels, dates = header(buf)
   assert(labels == "Page 1 backlink #work" and vim.fn.winsaveview().topfill == 1, labels)
   local meta = run("meta", "--path", page.path)
   local updated = os.date("Updated %Y-%m-%d %H:%M", vim.fn.getftime(page.path))
   assert(dates == "Created " .. meta.created .. " · " .. updated, vim.inspect(dates))
   meta.created = ""
   require("track.title").attach(buf, meta)
   labels, dates = header(buf)
   assert(dates == updated and badge("#work"), vim.inspect(dates))
   assert(vim.fn.getline(1) == "First line" and not vim.bo.modified)
   api.nvim_win_set_cursor(0, { 1, 4 })
   vim.cmd.split()
   local other = open(record.path)
   assert(vim.wait(5000, function() return actions[other .. ":Record"] end))
   assert(statusline.get().kind == "record" and statusline.get(buf).kind == "page")
   badge("Page")()
   assert(vim.bo.filetype == "yaml" and api.nvim_buf_get_name(0):match("^track://meta/"))
   api.nvim_buf_set_lines(0, 0, -1, false, { "title: Decision", "tags: [work, result, group, other]" })
   vim.cmd.wq()
   assert(api.nvim_get_current_buf() == buf and badge("#result") and badge("+1") and loads == 2)
   assert(statusline.get().tags == 4)
   assert(not badge("#other"))
   assert(api.nvim_win_get_cursor(0)[2] == 4 and not vim.bo.modified)
   local hits
   local active = vim.env.TRACK_VAULT
   vim.env.TRACK_VAULT = root .. "/other"
   package.loaded.telescope = {}
   vim.ui.select = function(results) hits = results end
   badge("#work")()
   assert(vim.wait(5000, function() return hits and #hits == 2 end))
   assert(vim.env.TRACK_VAULT == root .. "/other")
   vim.env.TRACK_VAULT = active
   package.loaded.telescope = nil
   package.preload.telescope = function() error("no Telescope") end
   badge("1 backlink")()
   assert(vim.wait(5000, function() return vim.bo.buftype == "quickfix" end))
   local hit = assert(vim.fn.getqflist()[1])
   local filename = api.nvim_buf_get_name(hit.bufnr)
   assert(hit.bufnr == other and hit.lnum == 1)
   assert(vim.fn.fnamemodify(filename, ":t") == "Evidence--" .. record.id .. ".md", filename)
   assert(vim.uv.fs_lstat(filename).type == "link" and vim.uv.fs_realpath(filename) == vim.uv.fs_realpath(record.path))
   vim.cmd.cclose()

   local old = badge("Page")
   vim.cmd.bwipeout(buf)
   assert(statusline.get(buf) == nil)
   old()
   assert(not badge("Page") and api.nvim_get_current_buf() == other)
   vim.cmd.bwipeout(other)
   assert(not next(actions))
   buf = open(run("journal").path)
   assert(vim.wait(5000, function() return badge("Journal") end))
   vim.cmd.bwipeout(buf)
   vim.g.nagi, _G.nagi = nil, nil
   buf = open(page.path)
   assert(vim.wait(5000, function() return header(buf):find("1 backlink", 1, true) end))
   labels, dates = header(buf)
   assert(labels == "Page 1 backlink #work #result #group +1", labels)
   assert(dates and vim.endswith(dates, updated), vim.inspect(dates))
   assert(vim.fn.winsaveview().topfill == 1 and not vim.bo.modified)
end, debug.traceback)
for _, server in ipairs(vim.lsp.get_clients({ name = "track-lsp" })) do server:stop(true) end
vim.fn.delete(root, "rf")
assert(ok, err)
print("Track Nagi note header OK")
