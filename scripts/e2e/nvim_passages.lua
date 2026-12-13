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
local function check_cursor_line()
   vim.cmd.enew()
   local buf = vim.api.nvim_get_current_buf()
   vim.wo.conceallevel, vim.wo.concealcursor = 1, "nvc"
   local raw = { "# Title", "**bold** [[id|label]]", "~foo~", "~~bar~~" }
   local rendered = { "Title", "bold label", "foo", "bar" }
   vim.api.nvim_buf_set_lines(buf, 0, -1, false, raw)
   local passages = require("track.passages")
   passages.render()
   for _, active in ipairs({ 1, 2, 4, 3 }) do
      vim.api.nvim_win_set_cursor(0, { active, 0 })
      vim.cmd("redraw!")
      for row, source in ipairs(raw) do
         local cells = {}
         for col = 1, #source + 1 do
            cells[col] = vim.fn.screenstring(row, col)
         end
         local text = vim.trim(table.concat(cells))
         assert(text == (row == active and source or rendered[row]), text)
      end
   end
   vim.cmd("normal! $h")
   assert(vim.fn.col(".") == 4)
   vim.cmd("normal! $x")
   assert(vim.api.nvim_get_current_line() == "~foo")
   vim.cmd.split()
   assert(vim.wo.concealcursor == "")
   passages.render()
   for _, win in ipairs(vim.fn.win_findbuf(buf)) do
      assert(vim.wo[win].conceallevel == 1 and vim.wo[win].concealcursor == "nvc")
   end
   vim.cmd.close()
   vim.api.nvim_buf_delete(buf, { force = true })
end

local ok, err = pcall(function()
   check_cursor_line()
   run({"init"})
   local new = run({"new","--kind","record","--title","範囲","--body","採用する。**採用する**"})
   vim.cmd.edit(vim.fn.fnameescape(new.path))
   local buf=vim.api.nvim_get_current_buf()
   assert(new.path:match("/record/%d+%.md$"), new.path)
   assert(require("track.util").vault_of(buf), "record belongs to a vault")
   local p = require("track.passages")
   p.render()
   vim.cmd("normal! gg0f。3lv3l")
   vim.cmd("normal! \027")
   vim.ui.input=function(_, cb) cb("どの記録？") end
   p.add(buf)
   local result=run({"comment","list","--path",new.path})
   assert(result.threads[1].passage.quote=="採用する",vim.inspect(result))
   assert(result.threads[1].passage.start==17)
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
   p.render()
end)
vim.fn.delete(root,"rf")
vim.fn.delete(root .. "-cache","rf")
assert(ok,err)
