-- Run with nix run .#test-nvim -- --headless -u NONE -i NONE -n -l scripts/e2e/nvim_passages.lua
-- Keep the packaged plugin first so its client resolves the matching Nix CLI.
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
local ok, err = pcall(function()
   run({"init"})
   -- A GUI resolves Markdown images against the buffer name, independent of cwd.
   local asset = run({ "asset", "import", "docs/assets/logo.png" })
   assert(asset.ref == "../assets/logo.png" and asset.vault_ref == "assets/logo.png")
   for _, kind in ipairs({ "page", "record" }) do
      local note = run({ "new", "--kind", kind, "--title", "Logo " .. kind, "--body", "![Logo](" .. asset.ref .. ")" })
      vim.cmd.edit(vim.fn.fnameescape(note.path))
      local dir = vim.fs.dirname(vim.api.nvim_buf_get_name(0))
      local ref = assert(vim.api.nvim_get_current_line():match("%((.-)%)"))
      local path = vim.fs.normalize(vim.fs.joinpath(dir, vim.uri_decode(ref)))
      assert(vim.fn.filereadable(path) == 1 and vim.uv.fs_realpath(path) == vim.uv.fs_realpath(asset.path), path)
   end
   local new = run({"new","--kind","record","--title","範囲","--body","採用する。**採用する**"})
   vim.cmd.edit(vim.fn.fnameescape(new.path))
   local buf=vim.api.nvim_get_current_buf()
   assert(new.path:match("/record/%d+%.md$"), new.path)
   assert(require("track.util").vault_of(buf), "record belongs to a vault")
   local p = require("track.passages")
   vim.cmd("normal! gg0f。3lv3l")
   vim.cmd("normal! \027")
   vim.ui.input=function(_, cb) cb("どの記録？") end
   p.add(buf)
   local result=run({"comment","list","--path",new.path})
   assert(result.threads[1].passage.quote=="採用する",vim.inspect(result))
   assert(result.threads[1].passage.start==17)
   local function locate(raw, passage, pos, reason)
      local at, why = require("track.passage_tags").locate(raw, vim.fn.sha256(raw):sub(1, 32), passage)
      assert(at == pos and why == reason, vim.inspect({ at, why, pos, reason }))
   end
   local passage = result.threads[1].passage
   local original = "採用する。**採用する**"
   local intro = "導入。\n\n"
   locate(intro .. original, passage, #intro + 18)
   locate(original .. "\n" .. original, passage, nil, "ambiguous")
   locate("採用する。", passage, nil, "missing")
   vim.cmd("normal! gg0f。3lc4l文書形式")
   assert(vim.api.nvim_get_current_line()=="採用する。**文書形式**")
   vim.cmd.undo()
   assert(vim.api.nvim_get_current_line()=="採用する。**採用する**")
   vim.cmd.redo()
   assert(vim.api.nvim_get_current_line()=="採用する。**文書形式**")
   vim.cmd("normal! gg0f。3lv3l")
   vim.cmd("normal! \027")
   p.add(buf)
   assert(#run({"comment","list","--path",new.path}).threads == 1)
   vim.cmd.write()
   local saved=run({"comment","list","--path",new.path})
   assert(saved.threads[2].passage.quote=="文書形式",vim.inspect(saved))

   -- A single remaining copy after deleting the selected line is ambiguous.
   local line = "採用する。"
   local repeated = run({ "new", "--kind", "page", "--title", "Repeat", "--body", line .. "\n" .. line })
   vim.cmd.edit(vim.fn.fnameescape(repeated.path))
   local b = vim.api.nvim_get_current_buf()
   vim.cmd("normal! 2G03lv3h")
   vim.cmd("normal! \027")
   p.add(b)
   local created = run({ "comment", "list", "--path", repeated.path }).threads[1]
   assert(created.passage.start == #line + 1 and created.passage.repeated_context)
   local function change(action, revision, extra)
      return run(vim.list_extend({
         "comment", action, "--path", repeated.path, "--thread", created.id, "--expect", tostring(revision),
      }, extra or {})).threads[1]
   end
   change("reply", 1, { "--body", "Saved reply" })
   change("resolve", 2)
   vim.api.nvim_buf_set_lines(b, 1, -1, false, {})
   vim.cmd("silent write")
   local function label(resolved)
      local seen
      vim.ui.select = function(items, opts)
         local t = items[1]
         assert(t.resolved == resolved and t.messages[2].body == "Saved reply")
         seen = opts.format_item(t)
      end
      p.list(b)
      assert(seen:find("[reattach: ambiguous]", 1, true) and seen:find("採用する", 1, true), seen)
   end
   label(true)
   local reopened = change("reopen", 3)
   locate(line .. "\n", reopened.passage, nil, "ambiguous")
   label(false)
   local moved = change("reattach", 4, { "--start", "0", "--end", tostring(#"採用する") })
   assert(not moved.passage.repeated_context and moved.history[1].repeated_context)
   locate(intro .. line, moved.passage, #intro + 1)

   -- A reversed multi-line selection preserves UTF-8 bytes and a combining mark.
   vim.api.nvim_buf_set_lines(b, 0, -1, false, { "**採用する**", "😀é!" })
   vim.cmd("normal! 2G0lvgg0")
   vim.cmd("normal! \027")
   local start, finish = p.selection(b)
   assert(start == 0 and finish == #"**採用する**\n😀é", vim.inspect({ start, finish }))
end)
vim.fn.delete(root,"rf")
vim.fn.delete(root .. "-cache","rf")
assert(ok,err)
