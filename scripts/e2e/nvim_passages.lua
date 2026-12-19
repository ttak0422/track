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
end)
vim.fn.delete(root,"rf")
vim.fn.delete(root .. "-cache","rf")
assert(ok,err)
