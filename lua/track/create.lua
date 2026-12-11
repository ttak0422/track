-- Open or create notes (keywords) from three entry points: a visual selection, a command argument, or a prompt.

local client = require("track.client")

local M = {}

-- create opens the note titled `title`, creating it only when none exists. Titles are link keywords,
-- so resolving an existing title instead of minting a duplicate keeps them unique. A freshly created
-- note is indexed by the CLI. Run `track reindex --full` separately when older unresolved links to
-- the new title should become backlinks. The LSP server reloads the keyword dictionary per request,
-- so no client-side cache refresh is needed.
function M.create(title, template, parent_path)
   title = vim.trim(title or "")
   if title == "" then
      vim.notify("track: empty title", vim.log.levels.WARN)
      return
   end

   local args = { "open", "--title", title }
   template = vim.trim(template or "")
   if template ~= "" then
      vim.list_extend(args, { "--template", template })
   end
   parent_path = vim.trim(parent_path or "")
   if parent_path ~= "" then
      -- The source note's title fills the template {{ parent }} (resolved server-side from this path).
      vim.list_extend(args, { "--parent-path", parent_path })
   end
   local data, err = client.run_json(args)
   if not data then
      vim.notify("track: " .. tostring(err), vim.log.levels.ERROR)
      return
   end

   require("track.editor_view").open(data.path)
end

-- prompt asks for a title (prefilled with `default`, e.g. the word under the cursor) and creates a note from it.
function M.prompt(default)
   vim.ui.input({ prompt = "Note title: ", default = default or "" }, function(input)
      if input and vim.trim(input) ~= "" then
         M.create(input)
      end
   end)
end

-- Keep the chosen vault and the attempted title while the user resolves a collision.
function M.distinct(initial)
   local vault = require("track.util").vault_of(0)
   if not vault then
      local current, err = require("track.vault").current()
      if not current then vim.notify(tostring(err), vim.log.levels.ERROR); return end
      vault = current.path
   end
   local create
   local function ask(label, previous)
      vim.ui.input({ prompt = label, default = previous }, function(input)
         if input and vim.trim(input) ~= "" then create(vim.trim(input)) end
      end)
   end
   create = function(title)
      local match = require("track.goda").lookup(vault, title)
      if not match then return end
      if match.found then
         ask(("Already used by note %s. New title: "):format(match.id), title)
         return
      end
      local result, err = client.run_json({ "new", "--title", title }, nil, { TRACK_VAULT = vault })
      if not result then
         if tostring(err):find("note already exists for title", 1, true) then
            local owner = require("track.goda").lookup(vault, title)
            if owner and owner.found then
               ask(("Already used by note %s. New title: "):format(owner.id), title)
               return
            end
         end
         vim.notify("track: " .. tostring(err), vim.log.levels.ERROR)
         return
      end
      require("track.editor_view").open(result.path)
   end
   if initial == "" then ask("New note title: ", "") else create(initial) end
end

-- from_visual creates a note titled with the last visual selection.
function M.from_visual()
   local s = vim.fn.getpos("'<")
   local e = vim.fn.getpos("'>")
   local last = vim.api.nvim_buf_get_lines(0, e[2] - 1, e[2], false)[1] or ""
   local end_col = math.min(e[3], #last)
   local lines = vim.api.nvim_buf_get_text(0, s[2] - 1, s[3] - 1, e[2] - 1, end_col, {})
   M.create(table.concat(lines, " "))
end

return M
