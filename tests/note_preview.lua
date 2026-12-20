-- The commands use a real disposable vault and the CLI in both editors.
local api = vim.api
local root = vim.fn.tempname()
vim.fn.mkdir(root, "p")
vim.env.TRACK_VAULT, vim.env.TRACK_CONFIG = root .. "/vault", root .. "/config.yaml"
vim.fn.writefile({ "cache_dir: " .. root .. "/cache" }, vim.env.TRACK_CONFIG)
local client = require("track.client")
local function run(...)
   local data, err = client.run_json({ ... })
   assert(data, err)
   return data
end

local ok, err = xpcall(function()
   run("init")
   vim.fn.writefile({ "queries:", "  shortlist: 'TABLE title FROM #work SORT title LIMIT 1'" },
      vim.env.TRACK_VAULT .. "/.track/config.yml", "a")
   for i = 1, 6 do run("new", "--kind", "page", "--title", "候補 " .. i, "--tag", "work") end
   local doc = run("new", "--kind", "record", "--title", "Review", "--body", [[# Plan
- [x] Closed [#A] [due:2000-01-01]
- [-] Dropped [#A]
- [/] Next [#B]
- [ ] Due [#C] [due:2027-05-18]

```track-query
TABLE title, tags FROM #work SORT title
```
~~~track-query :layout board
saved: shortlist
~~~
````markdown
```track-query
TABLE title
```
````
```track-query
TABLE title FROM #absent
```
```track-query
TABLE unknown
```
```track-query
TABLE title]])
   run("comment", "add", "--path", doc.path, "--start", "2", "--end", "6", "--body", "Check plan", "--expect", "0")
   local notices = {}
   vim.notify = function(msg) notices[#notices + 1] = msg end
   require("track.commands").setup()
   vim.cmd.edit(vim.fn.fnameescape(doc.path))
   vim.bo.filetype = "markdown"
   local buf = api.nvim_get_current_buf()
   local original = api.nvim_buf_get_lines(buf, 0, -1, false)
   vim.env.TRACK_VAULT = root .. "/other"
   local function command(row, action)
      api.nvim_win_set_cursor(0, { row, 0 })
      vim.cmd.Track(action or "queryPreview")
   end
   local function marks()
      return api.nvim_buf_get_extmarks(buf, api.nvim_get_namespaces().track_preview, 0, -1, { details = true })
   end
   local function expect(row, label)
      assert(vim.wait(5000, function()
         local m = marks()
         return #m == 1 and m[1][2] == row - 1 and vim.inspect(m[1][4]):find(label, 1, true) ~= nil
      end), vim.inspect({ marks(), notices }))
   end
   command(8)
   expect(9, "first 5 shown")
   assert(#marks()[1][4].virt_lines == 7 and not vim.inspect(marks()):find("候補 6", 1, true))
   command(9)
   assert(#marks() == 0)
   command(10)
   expect(12, "候補 1")
   assert(#marks()[1][4].virt_lines == 3)
   command(18)
   expect(20, "0 rows")
   command(22)
   assert(vim.wait(5000, function() return #notices == 1 end) and notices[1]:find("unknown"))
   command(15)
   command(25)
   assert(#notices == 3 and #marks() == 0)

   command(1, "taskPreview")
   expect(1, "1/4 done")
   assert(vim.inspect(marks()):find("Due 2027-05-18", 1, true))
   command(1, "taskPreview")
   assert(#marks() == 0)
   local tags, svg = {}, nil
   vim.g.nagi, _G.nagi = true, {
      tag_chunk = function(opts)
         assert(opts.buf == buf and not tags[opts.text])
         tags[opts.text] = opts
         return { opts.text, "Special" }, function() tags[opts.text] = nil end
      end,
      svg = function(b, row, col, opts)
         assert(b == buf and row == 0 and col == 0 and opts.virt_text_pos == "eol")
         svg = opts.source
         return function() svg = nil end
      end,
   }
   command(1, "taskPreview")
   assert(vim.wait(5000, function() return tags["1/4 done"] end), vim.inspect(notices))
   assert(svg:find('width="25"', 1, true) and tags["1 cancelled"] and not tags["#A"])
   local rendered = marks()
   assert(#rendered == 1 and rendered[1][3] == 0 and rendered[1][4].virt_text_pos == "eol")
   local parts = vim.tbl_map(function(chunk) return chunk[1] end, rendered[1][4].virt_text)
   assert(table.concat(parts) == "1/4 done 1 cancelled #B Due 2027-05-18")
   tags["#B"].on_click()
   assert(vim.fn.line(".") == 4)
   tags["Due 2027-05-18"].on_click()
   assert(vim.fn.line(".") == 5)
   local previous = tags["#B"]
   command(1, "taskPreview")
   assert(#marks() == 0 and not next(tags) and not svg)
   previous.on_click()
   assert(vim.fn.line(".") == 1)
   nagi.svg = function() error("too many inline SVGs") end
   command(1, "taskPreview")
   expect(1, "1/4 done")
   assert(not svg and tags["#B"])
   -- A late comment refresh on the same heading must never split the task labels.
   require("track.passages").attach(buf)
   assert(vim.wait(5000, function() return tags["1 thread"] end), vim.inspect(notices))
   local ns = api.nvim_get_namespaces().track_passage_counts
   local threads = api.nvim_buf_get_extmarks(buf, ns, 0, -1, { details = true })
   assert(#threads == 1 and threads[1][2] == 0 and #marks() == 1)
   assert(marks()[1][4].priority > 4096 and marks()[1][4].priority < threads[1][4].priority)
   command(8)
   assert(tags["1 thread"] and vim.tbl_count(tags) == 1 and not svg)
   expect(9, "候補 2")
   assert(not vim.bo.modified and vim.deep_equal(original, api.nvim_buf_get_lines(buf, 0, -1, false)))
   api.nvim_buf_set_lines(buf, 0, 1, false, { "# Changed" })
   api.nvim_exec_autocmds("TextChanged", { buffer = buf })
   assert(#marks() == 0)
   command(1, "taskPreview")
   assert(notices[#notices]:find("save the note") and vim.bo.modified)
   local cancelled, finish
   client.run_json_async = function(_, cb)
      finish = cb
      return function() cancelled = true end
   end
   command(8)
   vim.cmd("bwipeout!")
   assert(cancelled and not next(tags))
   finish({ count = 0, columns = { "title" }, rows = {} })
end, debug.traceback)
vim.fn.delete(root, "rf")
assert(ok, err)
print("Track query and task previews OK")
