-- Telescope-backed note search.

local client = require("track.client")
local editor_view = require("track.editor_view")

local M = {}

local function load_telescope()
   local ok_pickers, pickers = pcall(require, "telescope.pickers")
   local ok_finders, finders = pcall(require, "telescope.finders")
   local ok_conf, conf_mod = pcall(require, "telescope.config")
   local ok_actions, actions = pcall(require, "telescope.actions")
   local ok_state, action_state = pcall(require, "telescope.actions.state")
   local ok_display, entry_display = pcall(require, "telescope.pickers.entry_display")
   local ok_sorters, sorters = pcall(require, "telescope.sorters")
   if not (ok_pickers and ok_finders and ok_conf and ok_actions and ok_state and ok_display and ok_sorters) then
      vim.notify("track: telescope.nvim is required for this command", vim.log.levels.ERROR)
      return nil
   end
   return {
      pickers = pickers,
      finders = finders,
      conf = conf_mod.values,
      actions = actions,
      action_state = action_state,
      entry_display = entry_display,
      sorters = sorters,
   }
end

-- Display title for one result, falling back to the note id when untitled.
-- Identify results from named vaults while keeping local titles short.
local function vault_suffix(result)
   local vault = result.vault
   if type(vault) == "string" and vault ~= "" then
      return " [" .. vault .. "]"
   end
   return ""
end

local function result_title(result)
   return (result.title or ("#" .. tostring(result.note_id or "?"))) .. vault_suffix(result)
end

-- Fields shared by every entry regardless of scope. lnum is the 1-based line the
-- grep previewer scrolls to and highlights; nil means no known location, which
-- leaves the preview at the top of the file. Opening jumps via value.line instead.
local function base_entry(result, lnum, path)
   return {
      value = result,
      path = path,
      filename = path,
      lnum = lnum,
   }
end

-- Build a scope-aware entry maker.
-- Title search shows just the title; body search shows the title alongside the
-- matched line, and positions the previewer/cursor on that line.
local function make_entry_maker(telescope, scope)
   if scope ~= "body" then
      return function(result, path)
         -- Title hits carry no matched line, so no lnum: the preview shows the top
         -- of the note instead of pointlessly highlighting line 1.
         local entry = base_entry(result, nil, path)
         if not entry then
            return nil
         end
         entry.display = result_title(result)
         entry.ordinal = entry.display
         return entry
      end
   end

   local displayer = telescope.entry_display.create({
      separator = "  ",
      items = { { width = 30 }, { remaining = true } },
   })
   return function(result, path)
      -- line can be 0: the CLI's sentinel for "matched, but no single line holds the
      -- query terms" — treated like a title hit (no jump) rather than faked as line 1.
      local line = (result.line and result.line > 0) and result.line or nil
      local entry = base_entry(result, line, path)
      if not entry then
         return nil
      end
      local title = result_title(result)
      local snippet = result.snippet or ""
      entry.display = function()
         return displayer({ title, { snippet, "Comment" } })
      end
      entry.ordinal = title .. " " .. snippet
      return entry
   end
end

-- Open the note backing `selection`, jumping to its matched line when present.
local function open_note(selection, window)
   if not editor_view.open(selection.value.path, { window = window }) then
      return
   end
   local line = selection.value.line
   if line and line > 0 then
      pcall(vim.api.nvim_win_set_cursor, 0, { line, 0 })
      vim.cmd("normal! zz")
   end
end

local function copy_mapping(telescope, map, source_path, allowed)
   if not map then
      return
   end
   for _, mode in ipairs({ "i", "n" }) do
      map(mode, "<C-y>", function()
         local selection = telescope.action_state.get_selected_entry()
         if selection and selection.value and selection.value.path and (not allowed or allowed(selection)) then
            editor_view.copy_link(selection.value.path, source_path)
         end
      end)
   end
end

local function open_selection(telescope, prompt_bufnr)
   local selection = telescope.action_state.get_selected_entry()
   telescope.actions.close(prompt_bufnr)
   if not selection or not selection.value or not selection.value.path then
      return
   end
   open_note(selection)
end

local function available(entry)
   return editor_view.available(entry.value.path)
end

-- Let Telescope keep its normal selection, history and QuickfixCmd hooks.
-- Only explicit exports need aliases for every row, never typing or preview.
local function search_quickfix(actions, picker, current)
   local function prepare(entries)
      if #entries == 0 then return false end
      local results = {}
      for i, entry in ipairs(entries) do
         if not current(entry) or not available(entry) then return false end
         results[i] = entry.value
      end
      local paths, err = editor_view.export_paths(results)
      if not paths then
         vim.notify("track: " .. tostring(err), vim.log.levels.ERROR)
         return false
      end
      for i, entry in ipairs(entries) do
         entry.path, entry.filename = paths[i], paths[i]
      end
      return true
   end

   -- Default Ctrl-Q and Alt-Q combine sending with opening. A rejected
   -- export must leave the previous list and the current picker untouched.
   local blocked
   for _, name in ipairs({ "send_to_qflist", "send_selected_to_qflist" }) do
      actions[name]:replace_if(function()
         local entries = {}
         if name == "send_selected_to_qflist" then
            entries = picker:get_multi_selection()
         elseif picker.manager then
            for entry in picker.manager:iter() do entries[#entries + 1] = entry end
         end
         blocked = not prepare(entries)
         return blocked
      end, function() end)
   end
   actions.open_qflist:replace_if(function() return blocked end, function() blocked = false end)
end

-- Resolve the canonical note once on selection, including when the preview
-- used an ID path. Only interactive searches can override Enter to create.
local function note_mappings(telescope, prompt_bufnr, map, source_path, current)
   local picker = telescope.action_state.get_current_picker(prompt_bufnr)
   copy_mapping(telescope, map, source_path, current)
   search_quickfix(telescope.actions, picker, current)
   for _, window in ipairs({ "horizontal", "vertical", "tab" }) do
      telescope.actions["select_" .. window]:replace(function()
         local selection = telescope.action_state.get_selected_entry()
         if not current(selection) or not available(selection) then return end
         telescope.actions.close(prompt_bufnr)
         open_note(selection, window)
      end)
   end
end

-- Only <CR> on a complete, empty page search can create a new page.
local function select_or_create(telescope, prompt_bufnr, finder, prompt)
   local selection = telescope.action_state.get_selected_entry()
   local title = vim.trim(prompt)
   if selection and finder:owns(selection) and selection.value and selection.value.path then
      if not available(selection) then return end
      telescope.actions.close(prompt_bufnr)
      open_note(selection)
      return
   end
   if finder.result_count > 0 then
      vim.notify("track: search results are still being selected", vim.log.levels.WARN)
      return
   end
   if finder.summary then
      vim.notify("track: incomplete search. Check the vault with track doctor before creating a note.", vim.log.levels.WARN)
      return
   end
   if finder.kind ~= "page" then
      vim.notify("track: no matching " .. finder.kind .. "s", vim.log.levels.INFO)
      return
   end
   telescope.actions.close(prompt_bufnr)
   if title == "" then
      vim.notify("track: type a title to create a page", vim.log.levels.WARN)
      return
   end
   require("track.create").open_page(title)
end

local function backlink_title(backlink)
   return backlink.title or ("#" .. tostring(backlink.note_id or "?"))
end

-- Build entries for the backlinks picker: the note title is the primary column and the matched line
-- is shown alongside it, so the opaque epoch filename never surfaces. value carries the path and line
-- that open_selection jumps to.
local function make_backlink_entry(telescope)
   local displayer = telescope.entry_display.create({
      separator = "  ",
      items = { { width = 30 }, { remaining = true } },
   })
   return function(backlink)
      local start = (backlink.range or {}).start or {}
      local line = (start.line or 0) + 1
      local title = backlink_title(backlink)
      local preview = backlink.preview or ""
      local path, err = editor_view.preferred(backlink.path)
      if not path then
         vim.notify("track: " .. tostring(err), vim.log.levels.ERROR)
         return nil
      end
      return {
         value = { path = backlink.path, line = line },
         path = path,
         filename = path,
         lnum = line,
         display = function()
            return displayer({ title, { preview, "Comment" } })
         end,
         ordinal = title .. " " .. preview,
      }
   end
end

local function make_template_entry(template)
   local name = template.name or ("#" .. tostring(template.id or "?"))
   local path, err = editor_view.preferred(template.path or "")
   if not path then
      vim.notify("track: " .. tostring(err), vim.log.levels.ERROR)
      return nil
   end
   return {
      value = template,
      display = name,
      ordinal = name,
      path = path,
      filename = path,
      lnum = 1,
   }
end

local function make_note_entry(note)
   local title = result_title(note)
   local path, err = editor_view.preferred(note.path or "")
   if not path then
      vim.notify("track: " .. tostring(err), vim.log.levels.ERROR)
      return nil
   end
   return {
      value = note,
      display = title,
      ordinal = title,
      path = path,
      filename = path,
      lnum = 1,
   }
end

local function pick(scope, opts)
   opts = opts or {}
   if opts.kind and opts.kind ~= "page" and opts.kind ~= "record" and opts.kind ~= "journal" then
      vim.notify("track: search kind must be page, record or journal", vim.log.levels.ERROR)
      return
   end
   local source_path = editor_view.current_source()
   local telescope = load_telescope()
   if not telescope then
      return
   end

   local limit = tostring(opts.limit or 100)
   local picker_opts = vim.tbl_extend("force", opts, {
      default_text = opts.default_text or opts.query,
   })
   local function current_prompt(prompt_bufnr)
      local picker = telescope.action_state.get_current_picker(prompt_bufnr)
      local line = vim.api.nvim_buf_get_lines(prompt_bufnr, 0, 1, false)[1] or ""
      return line:sub(#picker.prompt_prefix + 1)
   end
   local active_prompt
   local function is_current(query)
      return active_prompt and vim.api.nvim_buf_is_valid(active_prompt) and vim.trim(current_prompt(active_prompt)) == query
   end
   local finder = require("track.search_finder").new({
      scope = scope,
      kind = opts.kind,
      limit = limit,
      entry_maker = make_entry_maker(telescope, scope),
      is_current = is_current,
   })
   local title = opts.prompt_title or ("Track " .. finder.kind .. " " .. scope .. " search")

   -- Show incomplete results in the picker itself. Repeated edits to the
   -- prompt should not raise a notification on each keystroke.
   local status_text = picker_opts.get_status_text or telescope.conf.get_status_text
   picker_opts.get_status_text = function(picker, status)
      if finder.refreshing then return "Updating" end
      if finder.refresh_error then return "Refresh failed" end
      local info = finder.summary
      if not info or not is_current(finder.prompt) then
         return status_text(picker, status)
      end
      local labels = {}
      if info.partial then table.insert(labels, "Partial") end
      if info.truncated then table.insert(labels, "Top " .. info.count) end
      local text = table.concat(labels, " · ")
      local available = vim.api.nvim_win_get_width(picker.prompt_win)
         - vim.fn.strdisplaywidth(picker.prompt_prefix .. current_prompt(picker.prompt_bufnr)) - 2
      if info.truncated and vim.fn.strdisplaywidth(text .. " · raise limit") <= available then
         return text .. " · raise limit"
      end
      if vim.fn.strdisplaywidth(text) <= available then return text end
      return available >= 1 and "…" or ""
   end

   telescope.pickers
      .new(picker_opts, {
         prompt_title = title,
         finder = finder,
         -- The CLI already ranks results (title exact > prefix > mtime DESC) and the
         -- finder re-runs the query on each keystroke, so the backend is the
         -- source of truth for both filtering and order. An identity sorter preserves
         -- that order; generic_sorter would re-rank by fuzzy proximity to the prompt,
         -- demoting frequently-updated notes and dropping non-fuzzy-matching hits.
         sorter = telescope.sorters.empty(),
         -- The grep previewer scrolls the preview to entry.lnum and highlights that
         -- line (TelescopePreviewLine), so a body hit shows where it matched deep in
         -- a long note; file_previewer never jumps. Entries without an lnum (title
         -- scope, the line-0 sentinel) preview from the top as before.
         previewer = telescope.conf.grep_previewer(picker_opts),
         attach_mappings = function(prompt_bufnr, map)
            active_prompt = prompt_bufnr
            local picker = telescope.action_state.get_current_picker(prompt_bufnr)
            if type(picker.cache_picker) == "table" then picker.cache_picker.is_cached = false end
            finder:open(function(vault, repeat_query)
               if not vim.api.nvim_buf_is_valid(prompt_bufnr) then return end
               if repeat_query then picker:refresh() end
               -- Get the active vault from the background check instead of
               -- launching a synchronous CLI before the picker can open.
               if not opts.prompt_title and picker.prompt_border then
                  local suffix = type(vault) == "string" and vault ~= "" and (" [" .. vault .. "]") or ""
                  picker.prompt_title = title .. suffix
                  picker.prompt_border:change_title(picker.prompt_title)
               end
            end)
            local function current(selection)
               return finder:can_select(current_prompt(prompt_bufnr)) and finder:owns(selection)
            end
            note_mappings(telescope, prompt_bufnr, map, source_path, current)
            telescope.actions.select_default:replace(function()
               -- Telescope updates get_current_line only when its debounced finder runs.
               -- Read the buffer itself so a just-typed prompt cannot open an old hit.
               local prompt = current_prompt(prompt_bufnr)
               if not finder:can_select(prompt) then
                  local err = finder.refresh_error
                  vim.notify("track: " .. (err or "search is still pending or failed"), vim.log.levels.WARN)
                  return
               end
               select_or_create(telescope, prompt_bufnr, finder, prompt)
            end)
            return true
         end,
      })
      :find()
end

function M.search_title(opts)
   pick("title", opts)
end

function M.search_body(opts)
   pick("body", opts)
end

local function pick_recent(order, opts)
   opts = opts or {}
   local telescope = load_telescope()
   if not telescope then return end
   local source_path = editor_view.current_source()
   require("track.recent").request(order, function(notes, title)
      local aliases = editor_view.preview_aliases()
      local entry = make_entry_maker(telescope, "title")
      telescope.pickers.new(opts, {
         prompt_title = opts.prompt_title or title,
         finder = telescope.finders.new_table({
            results = notes,
            entry_maker = function(note) return entry(note, aliases[note.path] or note.path) end,
         }),
         sorter = telescope.conf.generic_sorter(opts),
         previewer = telescope.conf.file_previewer(opts),
         attach_mappings = function(prompt_bufnr, map)
            note_mappings(telescope, prompt_bufnr, map, source_path, function(selection) return selection ~= nil end)
            telescope.actions.select_default:replace(function()
               local selection = telescope.action_state.get_selected_entry()
               if not selection or not available(selection) then return end
               telescope.actions.close(prompt_bufnr)
               open_note(selection)
            end)
            return true
         end,
      }):find()
   end)
end

function M.recent_created(opts)
   pick_recent("created", opts)
end

function M.recent_opened(opts)
   pick_recent("opened", opts)
end

-- backlinks shows the notes linking to the current note in a Telescope picker, titled by note title
-- with the matched line as context. The epoch filename stays hidden in the entry value.
function M.backlinks(opts)
   opts = opts or {}
   local source_path = editor_view.current_source()
   local telescope = load_telescope()
   if not telescope then
      return
   end

   require("track.backlinks").request(function(result)
      if #result == 0 then
         vim.notify("track: no backlinks", vim.log.levels.INFO)
         return
      end
      local picker_opts = vim.tbl_extend("force", opts, {})
      telescope.pickers
         .new(picker_opts, {
            prompt_title = "Track backlinks",
            finder = telescope.finders.new_table({
               results = result,
               entry_maker = make_backlink_entry(telescope),
            }),
            sorter = telescope.conf.generic_sorter(picker_opts),
            -- Backlink entries know their referencing line; the grep previewer
            -- scrolls to it and highlights it, like the body-search picker.
            previewer = telescope.conf.grep_previewer(picker_opts),
            attach_mappings = function(prompt_bufnr, map)
               copy_mapping(telescope, map, source_path)
               telescope.actions.select_default:replace(function()
                  open_selection(telescope, prompt_bufnr)
               end)
               return true
            end,
         })
         :find()
   end)
end

-- on_this_day lists notes worked on the date represented by the current daily
-- journal. Entries carry real paths, so Telescope selection opens them with
-- the same <CR> flow as other track pickers.
function M.on_this_day(opts)
   opts = opts or {}
   local source_path = editor_view.current_source()
   local telescope = load_telescope()
   if not telescope then
      return
   end

   require("track.on_this_day").request(function(notes, date)
      if #notes == 0 then
         vim.notify("track: no notes worked on " .. date, vim.log.levels.INFO)
         return
      end
      local picker_opts = vim.tbl_extend("force", opts, {})
      telescope.pickers
         .new(picker_opts, {
            prompt_title = "Track on this day: " .. date,
            finder = telescope.finders.new_table({
               results = notes,
               entry_maker = make_note_entry,
            }),
            sorter = telescope.conf.generic_sorter(picker_opts),
            previewer = telescope.conf.file_previewer(picker_opts),
            attach_mappings = function(prompt_bufnr, map)
               copy_mapping(telescope, map, source_path)
               telescope.actions.select_default:replace(function()
                  open_selection(telescope, prompt_bufnr)
               end)
               return true
            end,
         })
         :find()
   end)
end

function M.search_templates(opts)
   opts = opts or {}
   local source_path = editor_view.current_source()
   local telescope = load_telescope()
   if not telescope then
      return
   end

   local data, err = client.run_json({ "template", "list" })
   if not data then
      vim.notify("track: " .. tostring(err), vim.log.levels.ERROR)
      return
   end
   local picker_opts = vim.tbl_extend("force", opts, {
      default_text = opts.default_text or opts.query,
   })

   telescope.pickers
      .new(picker_opts, {
         prompt_title = "Track templates",
         finder = telescope.finders.new_table({
            results = data.templates or {},
            entry_maker = make_template_entry,
         }),
         sorter = telescope.conf.generic_sorter(picker_opts),
         previewer = telescope.conf.file_previewer(picker_opts),
         attach_mappings = function(prompt_bufnr, map)
            copy_mapping(telescope, map, source_path)
            telescope.actions.select_default:replace(function()
               open_selection(telescope, prompt_bufnr)
            end)
            return true
         end,
      })
      :find()
end

-- Use this, or editor_view.generic_files(), when a generic file picker should see title names.
-- follow is required for finders that otherwise omit symlinked files. The view is never a vault.
function M.files(opts)
   local picker_opts, err = editor_view.generic_files(opts)
   if not picker_opts then
      vim.notify("track: " .. tostring(err), vim.log.levels.ERROR)
      return
   end
   local telescope = load_telescope()
   local ok, builtin = pcall(require, "telescope.builtin")
   if not telescope or not ok then
      return
   end
   local user_mappings = picker_opts.attach_mappings
   picker_opts.attach_mappings = function(prompt_bufnr, map)
      if user_mappings and user_mappings(prompt_bufnr, map) == false then
         return false
      end
      telescope.actions.select_default:replace(function()
         local selection = telescope.action_state.get_selected_entry()
         telescope.actions.close(prompt_bufnr)
         if not selection then
            return
         end
         local path = selection.path or selection.filename or selection.value
         if type(path) == "string" then
            if path:sub(1, 1) ~= "/" then
               path = picker_opts.cwd .. "/" .. path
            end
            editor_view.open(path)
         end
      end)
      return true
   end
   builtin.find_files(picker_opts)
end

return M

