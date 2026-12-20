-- Run with nix run .#test-nvim -- --headless -u NONE -i NONE -n -l tests/nagi_passages.lua
-- Only the Nagi tag and picker are stand-ins. Use the real CLI and Neovim buffer.
local api = vim.api
local root = vim.fn.tempname()
vim.env.TRACK_VAULT, vim.env.TRACK_CONFIG = root, root .. ".yaml"
vim.env.TRACK_CACHE_DIR = root .. "-cache"
local config = require("track.config")
local client = require("track.client")
local passages = require("track.passages")
local function run(args)
   local result, err = client.run_json(args)
   assert(result, err)
   return result
end

local ok, err = xpcall(function()
   run({ "init" })
   config.setup({ debounce_ms = 5 })
   local doc = run({ "new", "--kind", "page", "--title", "Review", "--body", "same\nsame\n採用する。\nEnd" })
   vim.cmd.edit(vim.fn.fnameescape(doc.path))
   vim.bo.fileformat = "dos"
   vim.cmd("silent write")
   local buf = api.nvim_get_current_buf()
   local function add(start, finish, rev)
      run({ "comment", "add", "--path", doc.path, "--start", tostring(start), "--end", tostring(finish),
         "--body", "Question " .. rev, "--expect", tostring(rev) })
   end
   add(6, 10, 0) -- second occurrence, exact byte range
   add(12, 18, 1)
   add(18, 24, 2)
   local tags, reads = {}, 0
   local read = client.run_json_async
   client.run_json_async = function(args, cb)
      reads = reads + 1
      assert(vim.deep_equal(args, { "comment", "list", "--path", api.nvim_buf_get_name(buf) }))
      return read(args, cb)
   end
   local function counts()
      return api.nvim_buf_get_extmarks(buf, api.nvim_get_namespaces().track_passage_counts, 0, -1, { details = true })
   end
   passages.attach(buf)
   assert(vim.wait(3000, function() return #counts() == 2 end))
   assert(counts()[1][4].virt_text_pos == "eol" and counts()[2][4].virt_text[1][1] == "2 threads")
   vim.g.nagi = true
   local serial = 0
   _G.nagi = { tag_chunk = function(opts)
      assert(opts.buf == buf)
      serial = serial + 1
      local group = "ThreadTag" .. serial
      tags[group] = opts
      return { opts.text, group }, function() tags[group] = nil end
   end }
   config.options.nagi = false
   passages.attach(buf)
   vim.wait(10)
   assert(reads == 1 and #counts() == 2)
   config.options.nagi = true
   reads = 0
   api.nvim_exec_autocmds("BufEnter", { buffer = buf })
   passages.attach(buf)
   passages.attach(buf)
   local function tag(row)
      for _, mark in ipairs(counts()) do
         assert(mark[3] == 0 and mark[4].virt_text_pos == "eol")
         if mark[2] == row then return tags[mark[4].virt_text[1][2]] end
      end
   end
   local function expect(row, text)
      assert(vim.wait(3000, function()
         local item = tag(row)
         return item and item.text == text
      end), vim.inspect(tags))
   end
   expect(1, "1 thread")
   assert(#counts() == 2)
   expect(2, "2 threads")
   assert(reads == 1 and vim.tbl_count(tags) == 2 and not vim.bo.modified)
   local notices, prompts = {}, {}
   vim.notify = function(msg) table.insert(notices, msg) end
   vim.ui.select = function(items, opts, cb)
      table.insert(prompts, opts.prompt)
      if opts.prompt == "Comments" then
         assert(#items == 2 and items[2].passage.quote == "する")
         cb(items[2])
      else cb("resolve") end
   end
   tag(2).on_click()
   assert(vim.deep_equal(prompts, { "Comments", "Thread" }) and notices[1]:find("Question 2"))
   expect(2, "1 thread")
   assert(not vim.bo.modified)

   -- Ambiguous passages disappear, unique context moves, and edits do not launch a CLI.
   local old = tag(2)
   api.nvim_buf_set_lines(buf, 0, 0, false, { "Intro" })
   old.on_click()
   api.nvim_exec_autocmds("TextChanged", { buffer = buf })
   expect(3, "1 thread")
   assert(vim.tbl_count(tags) == 1 and reads == 1 and #prompts == 2)
   vim.cmd("silent write")
   expect(3, "1 thread")
   vim.cmd.edit()
   expect(3, "1 thread")
   assert(vim.tbl_count(tags) == 1 and not vim.bo.modified)
   tag(3).on_click()
   assert(#prompts == 3 and prompts[3] == "Thread" and not next(tags))
   local result = run({ "comment", "list", "--path", doc.path })
   assert(not result.threads[1].resolved and result.threads[2].resolved and result.threads[3].resolved)

   -- Selection is in on-disk bytes, even after the added CRLF and Japanese text.
   vim.cmd("normal! 4G0vl")
   vim.cmd("normal! \027")
   local first, last = passages.selection(buf)
   assert(first == 19 and last == 25)
   vim.ui.input = function(_, cb) cb("New") end
   passages.add(buf)
   expect(3, "1 thread")

   -- Switching off the GUI preserves the counts and releases native handles.
   config.options.nagi = false
   local previous = reads
   api.nvim_exec_autocmds("BufEnter", { buffer = buf })
   assert(vim.wait(3000, function() return #counts() == 1 end))
   assert(not next(tags) and reads == previous + 1)
   config.options.nagi = true
   api.nvim_exec_autocmds("BufEnter", { buffer = buf })
   expect(3, "1 thread")

   -- Wiping a buffer must cancel an in-flight read, even before it returns.
   local cancelled, requested
   client.run_json_async = function()
      requested = true
      return function() cancelled = true end
   end
   api.nvim_exec_autocmds("BufEnter", { buffer = buf })
   assert(vim.wait(1000, function() return requested end))
   vim.cmd.bwipeout()
   assert(cancelled and not next(tags))
end, debug.traceback)
vim.fn.delete(root, "rf")
vim.fn.delete(root .. "-cache", "rf")
assert(ok, err)
print("Nagi passage comments OK")
