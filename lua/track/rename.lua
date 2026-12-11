local M = {}

local function prompt(client, buf, target, previous)
   vim.ui.input({ prompt = "Rename " .. target.title .. " to: ", default = previous }, function(input)
      input = vim.trim(input or "")
      if input == "" or input == target.title then return end
      if not vim.api.nvim_buf_is_valid(buf) or vim.uri_from_bufnr(buf) ~= target.uri or not client.attached_buffers[buf] then
         vim.notify("track: the source buffer changed; start the rename again", vim.log.levels.WARN)
         return
      end
      local function retry(owner)
         vim.notify(("track: %s is already used by note %s"):format(input, owner), vim.log.levels.WARN)
         vim.schedule(function() prompt(client, buf, target, input) end)
      end
      local match = require("track.goda").lookup(client.config.root_dir, input)
      if not match then return end
      if match.found and match.id ~= target.note_id then
         retry(match.id)
         return
      end
      local versions = {}
      for open_buf in pairs(client.attached_buffers) do
         if vim.api.nvim_buf_is_loaded(open_buf) then
            versions[vim.uri_from_bufnr(open_buf)] = vim.api.nvim_buf_get_changedtick(open_buf)
         end
      end
      client:request("track/renameNote", {
         textDocument = { uri = target.uri }, position = target.position,
         expectedID = target.note_id, expectedTitle = target.title, newName = input,
      }, function(err, result)
         if err or not result then
            vim.notify("track: " .. (err and err.message or "rename returned no result"), vim.log.levels.ERROR)
            return
         end
         if result.conflict then retry(result.conflict); return end
         if result.edit then
            for uri in pairs(result.edit.changes or {}) do
               local edited = vim.uri_to_bufnr(uri)
               if not vim.api.nvim_buf_is_loaded(edited) or versions[uri] ~= vim.api.nvim_buf_get_changedtick(edited) then
                  vim.notify("track: title changed, but a reference buffer changed during rename. Review its links before saving.", vim.log.levels.ERROR)
                  return
               end
            end
            vim.lsp.util.apply_workspace_edit(result.edit, client.offset_encoding or "utf-8")
         end
         vim.notify(("track: renamed to %s (%d references updated)"):format(input, result.updated))
      end, buf)
   end)
end

function M.action(command, ctx)
   local client = vim.lsp.get_client_by_id(ctx.client_id)
   local target = (command.arguments or {})[1]
   if not client or not target or not target.note_id then
      vim.notify("track: use the matching track-lsp to rename a note", vim.log.levels.WARN)
      return
   end
   prompt(client, ctx.bufnr, target, target.title)
end

function M.at_cursor()
   local buf = vim.api.nvim_get_current_buf()
   local client = vim.lsp.get_clients({ name = "track-lsp", bufnr = buf })[1]
   if not client then
      vim.notify("track: open a vault note to rename it", vim.log.levels.WARN)
      return
   end
   local params = vim.lsp.util.make_position_params(0, client.offset_encoding)
   client:request("textDocument/codeAction", {
      textDocument = params.textDocument, range = { start = params.position, ["end"] = params.position },
      context = { diagnostics = {}, only = { "refactor" } },
   }, function(err, actions)
      if err then vim.notify("track: " .. err.message, vim.log.levels.ERROR); return end
      for _, action in ipairs(actions or {}) do
         if action.command and action.command.command == "track.renameNote" then
            M.action(action.command, { client_id = client.id, bufnr = buf })
            return
         end
      end
      vim.notify("track: no local note to rename at the cursor", vim.log.levels.WARN)
   end, buf)
end

return M
