-- Metadata editor: a floating YAML buffer over the current note's editable sidecar metadata —
-- title, tags, description, cover image, icon, and typed props — saved through `track meta --edit -` so
-- parsing and validation live in the CLI (a changed title renames the note, backlinks included).
-- Saving (:w) validates and applies the document through the CLI. A failed save keeps the popup
-- open; title changes can update multiple files, so errors may require checking their state before
-- retrying. A successful save closes the popup.
local client = require("track.client")

local M = {}

-- Edit the current buffer's note metadata in a popup. The buffer must be a vault note file; the CLI
-- resolves it via --path and errors otherwise.
function M.edit()
   local source_buf = vim.api.nvim_get_current_buf()
   local note_path = vim.api.nvim_buf_get_name(source_buf)
   if note_path == "" then
      vim.notify("track meta: current buffer has no file", vim.log.levels.ERROR)
      return
   end

   local meta, err = client.run_json({ "meta", "--path", note_path })
   if not meta then
      vim.notify("track meta: " .. err, vim.log.levels.ERROR)
      return
   end

   local lines = {
      "# note metadata — :w validates and saves; q closes",
      "# edit title / tags / description / image / props (a changed title renames the note)",
   }
   for _, line in ipairs(vim.split(meta.doc or "", "\n", { trimempty = true })) do
      table.insert(lines, line)
   end

   local buf = vim.api.nvim_create_buf(false, false)
   vim.api.nvim_buf_set_name(buf, "track://meta/" .. tostring(meta.id))
   vim.api.nvim_buf_set_lines(buf, 0, -1, false, lines)
   vim.bo[buf].filetype = "yaml"
   vim.bo[buf].buftype = "acwrite"
   vim.bo[buf].bufhidden = "wipe"
   vim.bo[buf].modified = false

   local width = math.min(math.max(60, math.floor(vim.o.columns * 0.5)), vim.o.columns - 4)
   local height = math.min(#lines, math.max(3, vim.o.lines - 6))
   local win = vim.api.nvim_open_win(buf, true, {
      relative = "editor",
      width = width,
      height = height,
      row = math.max(1, math.floor((vim.o.lines - height) / 2) - 1),
      col = math.floor((vim.o.columns - width) / 2),
      style = "minimal",
      border = "rounded",
      title = " note meta ",
      title_pos = "center",
   })

   local function close()
      if vim.api.nvim_win_is_valid(win) then
         vim.api.nvim_win_close(win, true)
      end
   end
   vim.keymap.set("n", "q", close, { buffer = buf, desc = "Close the meta popup" })

   local write_generation = 0
   vim.api.nvim_create_autocmd("BufWriteCmd", {
      buffer = buf,
      callback = function()
         write_generation = write_generation + 1
         local generation = write_generation
         -- The buffer text is the document; header lines are YAML comments the CLI ignores. No
         -- client-side parsing — the engine validates and applies the document.
         local safe, problem = require("track.editor_view").validate(source_buf)
         if not safe then
            -- Abort the write even if the buffer was initially unmodified (e.g. :wq).
            error(problem, 0)
         end
         local doc = table.concat(vim.api.nvim_buf_get_lines(buf, 0, -1, false), "\n") .. "\n"
         local saved, save_err = client.run_json({ "meta", "--path", note_path, "--edit", "-" }, doc)
         if not saved then
            -- Abort even for an initially unmodified buffer; :wq must not close on failure.
            error("track meta: " .. save_err .. ". A title change may have partially updated metadata or backlinks; verify before retrying.", 0)
         end
         vim.bo[buf].modified = false
         if vim.api.nvim_buf_is_loaded(source_buf) and vim.api.nvim_buf_get_name(source_buf) == note_path then
            local ok, reason = require("track.editor_view").refresh(source_buf)
            if not ok then vim.notify(reason, vim.log.levels.ERROR) end
            require("track.title").attach(source_buf, saved)
         end
         vim.notify("track meta: saved", vim.log.levels.INFO)
         -- Defer closing until BufWriteCmd has returned. :wq will close its own popup;
         -- closing it here would make :wq close the source window as well.
         vim.schedule(function()
            if generation == write_generation and vim.api.nvim_buf_is_valid(buf) and not vim.bo[buf].modified
               and vim.api.nvim_win_is_valid(win) and vim.api.nvim_win_get_buf(win) == buf then
               close()
            end
         end)
      end,
   })
end

return M
