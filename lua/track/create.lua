-- Open or create notes (keywords) from three entry points: a visual selection, a command argument, or a prompt.

local client = require("track.client")

local M = {}

-- Resolve the note titled `title`, creating it only when none exists. Titles are link keywords,
-- so resolving an existing title instead of minting a duplicate keeps them unique. A freshly created
-- note is indexed by the CLI. Run `track reindex --full` separately when older unresolved links to
-- the new title should become backlinks. The LSP server reloads the keyword dictionary per request,
-- so no client-side cache refresh is needed.
local function resolve_title(title, template, parent_path)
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

   return data.path
end

function M.create(title, template, parent_path)
   local path = resolve_title(title, template, parent_path)
   if path then require("track.editor_view").open(path) end
end

-- A body search can miss an existing page with this exact title. Reuse it,
-- but never open a record or journal hidden by the page picker.
function M.open_page(title)
   local path = resolve_title(title)
   if not path then return end
   local dir = vim.fn.fnamemodify(path, ":h:t")
   if dir ~= "page" and dir ~= "note" then
      vim.notify("track: this title is already in use. Choose another page title.", vim.log.levels.WARN)
      return
   end
   require("track.editor_view").open(path)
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
   local lines = vim.fn.getregion(vim.fn.getpos("'<"), vim.fn.getpos("'>"), { type = vim.fn.visualmode() })
   M.create(table.concat(lines, " "))
end

local function selection(opts)
   if opts.range == 0 or opts.line1 < 1 then return nil, "select text or supply a line range" end
   local first, last = opts.line1, opts.line2
   local start_col, end_col = 0, -1
   local a, b = vim.fn.getpos("'<"), vim.fn.getpos("'>")
   if a[2] == first and b[2] == last then
      local mode = vim.fn.visualmode()
      if mode == "\022" then return nil, "use a characterwise or linewise selection" end
      if mode == "v" then
         -- getregionpos handles multibyte characters and 'selection' = exclusive.
         local rows = vim.fn.getregionpos(a, b, { type = mode, eol = true })
         if #rows == 0 then return nil, "empty selection" end
         local left, right = rows[1][1], rows[#rows][2]
         if left[4] ~= 0 or right[4] ~= 0 then return nil, "select complete characters" end
         first, last = left[2], right[2]
         start_col = left[3] - 1
         end_col = math.min(right[3], #vim.api.nvim_buf_get_lines(0, last - 1, last, true)[1])
      end
   end
   local lines = vim.api.nvim_buf_get_text(0, first - 1, start_col, last - 1, end_col, {})
   local body = table.concat(lines, "\n") .. "\n"
   if vim.trim(body) == "" then return nil, "empty selection" end
   return { first = first - 1, left = start_col, last = last - 1, right = end_col, body = body }
end

local function verified(path, body)
   local fd = vim.uv.fs_open(path, "r", 0)
   if not fd then return false end
   local saved = vim.uv.fs_read(fd, #body + 1, 0)
   vim.uv.fs_close(fd)
   return saved == body
end

-- Create first, then make a single undoable edit. Never save the source on
-- the user's behalf. A failure after creation leaves two copies of the text.
function M.extract(opts)
   local edit = require("track.note_edit")
   local source, err = edit.capture()
   if not source then return vim.notify("track: " .. err, vim.log.levels.ERROR) end
   local range, problem = selection(opts)
   if not range then return vim.notify("track: " .. problem, vim.log.levels.WARN) end
   local copy = opts.fargs[1] == "--copy"
   local function create(input)
      local title = vim.trim(input or "")
      if title == "" then return end
      local ok, reason = edit.check(source)
      if not ok then return vim.notify("track: " .. reason, vim.log.levels.WARN) end
      local data, failure = client.run_json({ "new", "--title", title }, range.body, { TRACK_VAULT = source.vault })
      if not data then return vim.notify("track: " .. tostring(failure), vim.log.levels.ERROR) end
      if copy then return vim.notify("track: copied selection to " .. title) end
      local function keep(message)
         vim.notify("track: created " .. data.path .. ", source unchanged: " .. message, vim.log.levels.WARN)
      end
      if not verified(data.path, range.body) then return keep("could not verify text") end
      local info, link_err = require("track.editor_view").info(data.path, false, source.path)
      if not info or type(info.wikilink) ~= "string" or info.wikilink == "" then
         return keep(link_err or "no wikilink returned")
      end
      ok, reason = edit.check(source)
      if not ok then return keep(reason) end
      vim.api.nvim_buf_set_text(source.buf, range.first, range.left, range.last, range.right, { info.wikilink })
   end
   local title = table.concat(opts.fargs, " ", copy and 2 or 1)
   if title == "" then vim.ui.input({ prompt = "Extract to new page: " }, create) else create(title) end
end

return M
