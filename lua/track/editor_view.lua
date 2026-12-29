-- The only boundary between canonical Track identities and machine-local editor names.
-- The CLI owns the manifest and validates every alias. Never infer identity from a title filename.
local M = {}
local uv = vim.uv or vim.loop
local client = require("track.client")
local states = {} -- One session-wide guard, shared by every per-vault LSP client.
local installed = false

local function absolute(path)
   return vim.fn.fnamemodify(path, ":p"):gsub("/+$", "")
end

function M.enabled()
   return vim.env.TRACK_EDITOR_VIEW ~= nil and vim.env.TRACK_EDITOR_VIEW ~= ""
end

function M.canonical_path(path)
   if not path or path == "" then
      return ""
   end
   return uv.fs_realpath(path) or absolute(path)
end

local function under(path, root)
   return path == root or vim.startswith(path, root .. "/")
end

local function in_view(path)
   if not M.enabled() then
      return false
   end
   local root = absolute(vim.env.TRACK_EDITOR_VIEW)
   path = absolute(path)
   if under(path, root) then return true end
   -- The CLI returns physical paths even when a cache parent is a symlink.
   -- Resolve only the view root. The alias itself must still pass the manifest check.
   local physical = uv.fs_realpath(root)
   return physical ~= nil and under(path, physical)
end

local function track_path(path)
   if path == "" then
      return false
   end
   if in_view(path) then
      return true
   end
   local canonical = M.canonical_path(path)
   local root, kind = canonical:match("^(.*)/([^/]+)/%d+%.md$")
   if not root or (kind ~= "note" and kind ~= "page" and kind ~= "record" and kind ~= "journal") then
      return false
   end
   local stat = uv.fs_stat(root .. "/.track")
   local configured = require("track.config").options.vault_dir
   return (stat and stat.type == "directory") or (configured and M.canonical_path(root) == M.canonical_path(configured))
end

function M.info(path, check, source_path)
   local args = { "editor-path", "--path", path }
   if check then
      args[#args + 1] = "--check"
   end
   if source_path then
      vim.list_extend(args, { "--source-path", source_path })
   end
   local info, err = client.run_json(args)
   if not info then
      return nil, err
   end
   if type(info.path) ~= "string" or type(info.editor_path) ~= "string" then
      return nil, "editor-path returned an incomplete identity"
   end
   return info
end

function M.preferred(path)
   if not M.enabled() or not track_path(path) then
      return path
   end
   local info, err = M.info(path)
   if not info then
      return nil, err
   end
   return info.editor_path, nil, info
end

-- Batch an explicit Quickfix export by vault. Each CLI call validates all
-- the requested paths and publishes their aliases under one manifest lock.
function M.export_paths(results)
   local groups, paths = {}, {}
   for i, result in ipairs(results) do
      paths[i] = result.path
      if M.enabled() and track_path(result.path) then
         local vault = result.vault or ""
         if not groups[vault] then
            local args = { "editor-view" }
            if vault ~= "" then vim.list_extend(args, { "--vault", vault }) end
            groups[vault] = { args = args, indices = {} }
         end
         local group = groups[vault]
         vim.list_extend(group.args, { "--path", result.path })
         table.insert(group.indices, i)
      end
   end
   for _, group in pairs(groups) do
      local data, err = client.run_json(group.args)
      if not data then return nil, err end
      if type(data.entries) ~= "table" or #data.entries ~= #group.indices then
         return nil, "incomplete Quickfix export"
      end
      for j, i in ipairs(group.indices) do
         local entry = data.entries[j]
         if type(entry) ~= "table" or entry.path ~= paths[i] or type(entry.editor_path) ~= "string" or entry.editor_path == "" then
            return nil, "unexpected Quickfix target"
         end
         paths[i] = entry.editor_path
      end
   end
   return paths
end

-- A live buffer may have unsaved text behind an existing readable name.
-- Reuse that name for previews only while its symlink still targets the
-- original note. Other hits can use their canonical paths. Open/copy
-- revalidate a single selection through the CLI, avoiding one CLI per hit.
function M.preview_aliases()
   local aliases = {}
   if M.enabled() then
      for buf, state in pairs(states) do
         if not state.conflict and not state.switching and state.name
            and vim.api.nvim_buf_is_loaded(buf) and vim.api.nvim_buf_get_name(buf) == state.name
            and in_view(state.name) and uv.fs_readlink(state.name) == state.path then
            aliases[state.path] = state.name
         end
      end
   end
   return aliases
end

local function conflict(buf, reason)
   local message = "track editor view: " .. tostring(reason)
      .. ". Write blocked; preserve this buffer and any replacement file, compare them with the canonical note, and recover manually. No file was copied back or removed."
   states[buf] = states[buf] or {}
   states[buf].conflict = message
   if vim.api.nvim_buf_is_valid(buf) then
      vim.b[buf].track_editor_conflict = message
   end
   return nil, message
end

-- Both the editor and CLI verify this narrow move. The same manifest
-- entry must still link the same ID in the other document directory.
local function same_note(buf, info)
   local state = states[buf]
   if state.path == info.path then return true end
   local root, kind, file = state.path:match("^(.*)/([^/]+)/(%d+%.md)$")
   local other = ({ page = "record", record = "page" })[kind]
   local _, _, reason = uv.fs_lstat(state.path)
   if not other or reason ~= "ENOENT" or info.path ~= root .. "/" .. other .. "/" .. file
      or info.editor_path ~= state.name or not in_view(state.name) then return false end
   state.path = info.path
   vim.b[buf].track_canonical_path = info.path
   return true
end

local function retired(old, new)
   local before, _, reason = uv.fs_lstat(old)
   if not before then return reason == "ENOENT" end
   -- On case-insensitive filesystems the retired spelling can still name
   -- the exact same symlink. Never accept a replacement file here.
   local after = uv.fs_lstat(new)
   return before.type == "link" and after and before.dev == after.dev and before.ino == after.ino
end

-- :file sets Neovim's "not edited" flag (E13 on the next ordinary :write).
-- A split on the same name acknowledges the existing buffer without reading
-- or writing the file. Use a temporary tab so even a small window can do this.
local function adopt_file(buf, path)
   vim.api.nvim_buf_set_name(buf, path)
   vim.api.nvim_buf_call(buf, function()
      local tab = vim.api.nvim_get_current_tabpage()
      vim.cmd("silent noautocmd keepalt keepjumps tab split %")
      if vim.api.nvim_get_current_tabpage() ~= tab then
         vim.cmd("silent noautocmd keepalt keepjumps tabclose")
         vim.cmd("noautocmd tabnext " .. vim.api.nvim_tabpage_get_number(tab))
      end
   end)
end

-- Move a live buffer, keeping its number, undo history and pending changes.
-- Neovim normally reports a URI change only at :write. Reattach Track now
-- so references and rename see the new URI even with unsaved edits.
local function use_name(buf, info)
   local state = states[buf]
   if not state or state.switching or state.conflict then return not state or not state.conflict, state and state.conflict end
   if not same_note(buf, info) then return conflict(buf, "canonical note changed") end
   local name = vim.api.nvim_buf_get_name(buf)
   if absolute(name) == info.editor_path then return true end
   if absolute(name) ~= state.name then return conflict(buf, "buffer was renamed outside Track") end
   state.switching = true
   local clients = vim.lsp.get_clients({ bufnr = buf, name = "track-lsp", _uninitialized = true })
   for _, lsp in ipairs(clients) do
      vim.lsp.buf_detach_client(buf, lsp.id)
   end
   local ok, err = pcall(adopt_file, buf, info.editor_path)
   if ok then state.name = info.editor_path end
   state.switching = nil
   for _, lsp in ipairs(clients) do
      if not lsp:is_stopped() then vim.lsp.buf_attach_client(buf, lsp.id) end
   end
   if not ok then return conflict(buf, err) end
   return true
end

function M.refresh(buf)
   local state = states[buf]
   if not state or state.switching then return true end
   if state.conflict then return nil, state.conflict end
   -- An already retired name is safe to leave only via the previously
   -- verified canonical ID. Never ignore a replacement at the old path.
   local name = state.name
   local info, err = M.info(name)
   if not info and in_view(name) then
      local fresh = M.info(state.path)
      if fresh and fresh.editor_path ~= name and retired(name, fresh.editor_path) then info = fresh end
   end
   if not info then
      if tostring(err):find("publication is locked", 1, true) then return nil, err end
      return conflict(buf, err)
   end
   return use_name(buf, info)
end

function M.path_changed(_, change)
   if not change or not M.enabled() then return end
   for _, buf in ipairs(vim.api.nvim_list_bufs()) do
      local state = states[buf]
      if state and state.path == change.path and vim.api.nvim_buf_is_loaded(buf) then
         local ok, err = M.refresh(buf)
         if ok then require("track.title").attach(buf) else vim.notify(err, vim.log.levels.ERROR) end
      elseif change.previous ~= "" and vim.api.nvim_buf_get_name(buf) == change.previous
         and not vim.api.nvim_buf_is_loaded(buf) and retired(change.previous, change.editorPath) then
         -- Quickfix also owns unloaded buffer numbers. Verify the destination
         -- with the CLI before updating an existing result in place.
         local info = M.info(change.editorPath, true)
         if info and info.path == change.path then
            pcall(vim.api.nvim_buf_set_name, buf, info.editor_path)
            states[buf] = nil
         end
      end
   end
end

function M.attach(buf)
   if not vim.api.nvim_buf_is_valid(buf) or vim.bo[buf].buftype ~= "" then
      return true
   end
   local path = vim.api.nvim_buf_get_name(buf)
   if not M.enabled() or not track_path(path) then
      return true
   end
   if states[buf] then
      return not states[buf].conflict, states[buf].conflict
   end
   if not in_view(path) and not uv.fs_stat(path) then return true end
   local info, err = M.info(path)
   if not info then
      if tostring(err):find("publication is locked", 1, true) then return nil, err end
      return conflict(buf, err)
   end
   states[buf] = { path = info.path, name = absolute(path) }
   -- yes writes through a symlink. auto/no and either break* flag can replace its inode.
   vim.bo[buf].backupcopy = "yes"
   vim.b[buf].track_canonical_path = info.path
   return use_name(buf, info)
end

-- validate is also used before engine-backed mutations that do not run BufWritePre.
function M.validate(buf)
   buf = buf or vim.api.nvim_get_current_buf()
   local ok, err = M.attach(buf)
   if not ok then
      return nil, err
   end
   local state = states[buf]
   if not state or state.switching then
      return true
   end
   if state.conflict then
      return nil, state.conflict
   end
   local name = vim.api.nvim_buf_get_name(buf)
   local info, problem = M.info(name, true)
   if not info and name == state.name and in_view(name) then
      local refreshed, reason = M.refresh(buf)
      if not refreshed then return nil, reason end
      info, problem = M.info(vim.api.nvim_buf_get_name(buf), true)
   end
   if not info then
      return conflict(buf, problem)
   end
   if not same_note(buf, info) then
      return conflict(buf, "buffer identity changed from " .. state.path .. " to " .. info.path)
   end
   if not uv.fs_stat(state.path) then
      return conflict(buf, "canonical note is missing: " .. state.path)
   end
   if vim.bo[buf].backupcopy ~= "yes" then
      return nil, "track editor view: write requires setlocal backupcopy=yes (no breaksymlink or breakhardlink)"
   end
   for _, other in ipairs(vim.api.nvim_list_bufs()) do
      if other ~= buf and vim.api.nvim_buf_is_loaded(other) and vim.bo[other].buftype == "" then
         local other_name = vim.api.nvim_buf_get_name(other)
         local other_path = states[other] and states[other].path or M.canonical_path(other_name)
         if other_path == state.path then
            return nil, string.format(
               "track editor view: duplicate buffers %d and %d refer to %s; write blocked. Preserve edits and close the duplicate before saving.",
               buf, other, state.path
            )
         end
      end
   end
   return true
end

local function checked(buf)
   local ok, err = M.validate(buf)
   if not ok then
      error(err, 0)
   end
end

function M.setup()
   if installed then
      return
   end
   installed = true
   local group = vim.api.nvim_create_augroup("track_editor_view", { clear = true })
   vim.api.nvim_create_autocmd({ "BufReadPost", "BufNewFile" }, {
      group = group,
      callback = function(ev)
         local ok, err = M.attach(ev.buf)
         if not ok and not vim.b[ev.buf].track_editor_conflict_reported then
            vim.b[ev.buf].track_editor_conflict_reported = true
            vim.notify(err, vim.log.levels.ERROR)
         end
      end,
   })
   vim.api.nvim_create_autocmd({ "FocusGained", "BufEnter" }, {
      group = group,
      callback = function(ev)
         local state = states[ev.buf]
         if state and (state.conflict or state.switching) then return end
         local action = state and M.refresh or M.attach
         local ok, err = action(ev.buf)
         if not ok then vim.notify(err, vim.log.levels.ERROR) end
      end,
   })
   vim.api.nvim_create_autocmd("BufWritePre", {
      group = group,
      callback = function(ev)
         checked(ev.buf)
      end,
   })
   vim.api.nvim_create_autocmd({ "FileWritePre", "FileAppendPre" }, {
      group = group,
      callback = function(ev)
         -- Partial writes / :write another-note bypass BufWritePre and cannot establish buffer
         -- ownership. Recovery copies to an unrelated path remain available.
         if M.enabled() and track_path(ev.file) then
            error("track editor view: partial, append, or alternate-target writes to Track notes are unsupported; open the note and use normal :write", 0)
         end
      end,
   })
   vim.api.nvim_create_autocmd("BufWritePost", {
      group = group,
      callback = function(ev)
         -- A formatter may run after our pre-hook and replace an alias with a regular file.
         -- The replacement stays untouched; make the recovery conflict visible and sticky.
         local function verify()
            if not vim.api.nvim_buf_is_valid(ev.buf) then
               return
            end
            local ok, err = M.validate(ev.buf)
            if not ok then
               vim.bo[ev.buf].modified = true
               vim.notify(err, vim.log.levels.ERROR)
            end
         end
         verify()
         -- Also run after later BufWritePost formatters; this is detection, not support for
         -- arbitrary tools that rewrite aliases. Never repair or copy their output automatically.
         vim.schedule(verify)
      end,
   })
   -- A re-read resets local options, including backupcopy. Reattach it
   -- from the verified name, but keep a recovery conflict sticky until wipe.
   vim.api.nvim_create_autocmd("BufUnload", {
      group = group,
      callback = function(ev)
         local state = states[ev.buf]
         if state and not state.conflict and not state.switching then states[ev.buf] = nil end
      end,
   })
   vim.api.nvim_create_autocmd("BufWipeout", {
      group = group,
      callback = function(ev)
         states[ev.buf] = nil
      end,
   })
   for _, buf in ipairs(vim.api.nvim_list_bufs()) do
      if vim.api.nvim_buf_is_loaded(buf) then
         M.attach(buf)
      end
   end
end

-- A picker can outlive its results. Never turn a vanished hit into a new
-- file buffer via :edit, even when readable aliases are disabled.
function M.available(path)
   local info = uv.fs_stat(path)
   if info and info.type == "file" then return true end
   vim.notify("track: note is unavailable: " .. path, vim.log.levels.WARN)
   return false
end

-- Openings from Track all go through here. Reuse identity, not a visible basename or one LSP client.
-- Arbitrary Markdown attachments still open normally; the alias API is only for Track notes.
function M.open(path, opts)
   opts = opts or {}
   M.setup()
   local target = path
   local canonical = M.canonical_path(path)
   if M.enabled() and track_path(path) then
      local info, err = M.info(path)
      if not info then
         vim.notify("track editor view: " .. tostring(err), vim.log.levels.ERROR)
         return nil, err
      end
      canonical, target = info.path, info.editor_path
   end
   local found
   for _, buf in ipairs(vim.api.nvim_list_bufs()) do
      if vim.api.nvim_buf_is_loaded(buf) and vim.bo[buf].buftype == "" then
         local identity = states[buf] and states[buf].path or M.canonical_path(vim.api.nvim_buf_get_name(buf))
         if identity == canonical then
            if found then
               local err = "duplicate buffers refer to " .. canonical .. "; preserve edits and close the duplicate"
               vim.notify("track editor view: " .. err, vim.log.levels.ERROR)
               return nil, err
            end
            found = buf
         end
      end
   end
   -- Resolve the identity before creating an alternate window. A failed
   -- selection must not leave a split or a second copy of an open note.
   if opts.window == "horizontal" then vim.cmd.split()
   elseif opts.window == "vertical" then vim.cmd.vsplit()
   elseif opts.window == "tab" then vim.cmd("tab split") end
   if found then
      vim.cmd((opts.keepalt and "keepalt " or "") .. "buffer " .. found)
   else
      vim.cmd((opts.keepalt and "keepalt " or "") .. "edit " .. vim.fn.fnameescape(target))
   end
   return vim.api.nvim_get_current_buf()
end

function M.current_source()
   local path = vim.api.nvim_buf_get_name(0)
   return track_path(path) and path or nil
end

function M.copy_link(path, source_path)
   path = path or vim.api.nvim_buf_get_name(0)
   source_path = source_path or M.current_source()
   local info, err = M.info(path, false, source_path)
   if not info or type(info.wikilink) ~= "string" or info.wikilink == "" then
      vim.notify("track: " .. tostring(err or "no wikilink returned"), vim.log.levels.ERROR)
      return nil
   end
   vim.fn.setreg('"', info.wikilink)
   if vim.fn.has("clipboard") == 1 then
      vim.fn.setreg("+", info.wikilink)
   end
   vim.notify("track: copied " .. info.wikilink, vim.log.levels.INFO)
   return info.wikilink
end

-- Generic file finders must enumerate the view, not the canonical vault, and follow file symlinks.
function M.generic_files(opts)
   if not M.enabled() then
      return nil, "set TRACK_EDITOR_VIEW to an absolute machine-local directory first"
   end
   local data, err = client.run_json({ "editor-view" })
   if not data then
      return nil, err
   end
   local ignore = vim.deepcopy((opts or {}).file_ignore_patterns or {})
   ignore[#ignore + 1] = "manifest%.json$"
   return vim.tbl_extend("force", opts or {}, { cwd = data.root, follow = true, file_ignore_patterns = ignore })
end

return M

