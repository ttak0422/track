-- User command registration for track.nvim.

local client = require("track.client")
local util = require("track.util")

local M = {}
local subcommands = {}

local function cmd(name, fn, opts)
   vim.api.nvim_create_user_command(name, fn, opts or {})
end

local function command_names()
   local names = vim.tbl_keys(subcommands)
   table.sort(names)
   return names
end

local function help_topics(lead)
   local topics = vim.tbl_keys(subcommands)
   vim.list_extend(topics, { "commands", "options", "setup", "on_attach" })
   vim.list_extend(topics, vim.tbl_keys(require("track.config").defaults))
   table.sort(topics)
   return vim.tbl_filter(function(topic)
      return vim.startswith(topic, lead)
   end, topics)
end

local function register(name, fn, opts)
   opts = opts or {}
   subcommands[name] = {
      fn = fn,
      nargs = opts.nargs or 0,
      range = opts.range == true,
      complete = opts.complete,
      desc = opts.desc,
   }
end

local function validate_args(name, spec, opts)
   local nargs = #opts.fargs
   local expected = spec.nargs
   if expected == "?" then
      if nargs > 1 then
         vim.notify("track: " .. name .. " expects 0 or 1 arguments", vim.log.levels.ERROR)
         return false
      end
   elseif expected == "+" then
      if nargs == 0 then
         vim.notify("track: " .. name .. " expects at least one argument", vim.log.levels.ERROR)
         return false
      end
   elseif expected ~= "*" and nargs ~= expected then
      vim.notify("track: " .. name .. " expects " .. expected .. " arguments", vim.log.levels.ERROR)
      return false
   end
   if opts.range > 0 and not spec.range then
      vim.notify("track: " .. name .. " does not accept a range", vim.log.levels.ERROR)
      return false
   end
   return true
end

local function handle_track(opts)
   local name = opts.fargs[1]
   if not name then
      vim.ui.select(command_names(), { prompt = "Track command" }, function(choice)
         if choice then
            vim.cmd.Track(choice)
         end
      end)
      return
   end
   table.remove(opts.fargs, 1)
   opts.args = table.concat(opts.fargs, " ")

   local spec = subcommands[name]
   if not spec then
      vim.notify("track: unknown command " .. name, vim.log.levels.ERROR)
      return
   end
   if validate_args(name, spec, opts) then
      spec.fn(opts)
   end
end

local function complete_track(arg_lead, cmdline, cursor_pos)
   local split = vim.split(cmdline:sub(1, cursor_pos), " ", { plain = true, trimempty = true })
   local name = split[2]
   local names = command_names()

   if cmdline:match("^['<,'>]*Track%s*$") then
      return names
   end
   if #split <= 2 and name and not cmdline:sub(1, cursor_pos):match("%s$") then
      return vim.tbl_filter(function(candidate)
         return vim.startswith(candidate, name)
      end, names)
   end

   local spec = subcommands[name]
   if type(spec and spec.complete) == "function" then
      return spec.complete(arg_lead, cmdline, cursor_pos)
   elseif type(spec and spec.complete) == "string" then
      return vim.fn.getcompletion(arg_lead, spec.complete)
   end
end

function M.setup()
   register("help", function(opts)
      local topic = opts.fargs[1]
      if topic and not vim.tbl_contains(help_topics(topic), topic) then
         vim.notify("track: unknown help topic " .. topic .. ". Use :Track help <Tab> to list topics.", vim.log.levels.WARN)
         return
      end
      local tag = topic and ("track-" .. topic) or "track.nvim"
      local ok, err = pcall(vim.cmd.help, tag)
      if not ok then
         vim.notify("track: " .. tostring(err) .. "\nFor a manual install, run :helptags on Track's doc directory.", vim.log.levels.ERROR)
      end
   end, { nargs = "?", complete = help_topics, desc = "Read the local Track manual or jump to a command or setup option" })

   register("backup", function(opts)
      require("track.backup").run(opts.fargs)
   end, { nargs = "*", complete = function(lead, line, cursor)
      return require("track.backup").complete(lead, line, cursor)
   end, desc = "Back up saved vault files asynchronously to a checked .tar.gz archive" })

   register("web", function(opts)
      require("track.web").open(opts.fargs)
   end, { nargs = "*", desc = "Open the read-only local Web reader" })

   register("webSplit", function(opts)
      require("track.web").open(opts.fargs, true)
   end, { nargs = "*", desc = "Open or refresh the read-only Web reader in a Nagi split" })

   register("webStop", function()
      require("track.web").stop()
   end, { desc = "Stop the Web reader started by this editor" })

   register("dump", function(opts)
      util.open_scratch("track://dump", "json", require("track").dump(unpack(opts.fargs)))
   end, { nargs = "*", complete = function(lead, line, cursor)
      local used = vim.split(line:sub(1, cursor), "%s+", { trimempty = true })
      return vim.tbl_filter(function(name)
         return vim.startswith(name, lead) and not vim.tbl_contains(used, name)
      end, { "runtime", "vault", "cache" })
   end, desc = "Show selected runtime, vault or cache diagnostics without note data" })

   register("open", function(opts)
      local create = require("track.create")
      if opts.range > 0 then
         create.from_visual()
      elseif #opts.fargs > 0 then
         create.create(table.concat(opts.fargs, " "))
      else
         -- A bare :Track open prompts for a title from an empty field. It deliberately ignores the
         -- word under the cursor: in normal mode that <cword> is whatever the cursor happens to sit
         -- on, which seeded the prompt with unrelated text. Follow links with :Track follow / <CR>.
         create.prompt()
      end
   end, { nargs = "*", range = true, desc = "Open or create a track note by title (selection, args, or prompt); existing titles are reused" })

   register("extract", function(opts)
      require("track.create").extract(opts)
   end, { nargs = "*", range = true, desc = "Create a page from the selection and replace it with a link (--copy keeps the selection)" })

   register("paste_image", function()
      require("track.image").paste()
   end, { desc = "Import a clipboard image into this vault and insert a Markdown image" })

   register("rename", function()
      require("track.rename").at_cursor()
   end, { desc = "Rename this note or the local note linked under the cursor" })

   register("new", function(opts)
      require("track.create").distinct(table.concat(opts.fargs, " "))
   end, { nargs = "*", desc = "Create a distinct note, choosing another title when one is taken" })

   register("template", function(opts)
      require("track.template").open(table.concat(opts.fargs, " "))
   end, { nargs = "*", complete = function(arg_lead)
      return require("track.template").complete(arg_lead)
   end, desc = "Open or create a template by name" })

   register("from_template", function(opts)
      local template = opts.fargs[1] or ""
      local title = ""
      if #opts.fargs > 1 then
         local parts = {}
         for i = 2, #opts.fargs do
            parts[#parts + 1] = opts.fargs[i]
         end
         title = table.concat(parts, " ")
      end
      require("track.template").create_note(template, title)
   end, { nargs = "*", complete = function(arg_lead)
      return require("track.template").complete(arg_lead)
   end, desc = "Create a note from a template" })

   register("templates", function()
      require("track.telescope").search_templates()
   end, { desc = "Search templates with Telescope and open one for editing" })

   for _, scope in ipairs({ "title", "body" }) do
      local name = "search_" .. scope
      register(name, function(opts)
         local query, kind = opts.args, nil
         if opts.fargs[1] == "--kind" then
            kind = opts.fargs[2] or ""
            query = table.concat(opts.fargs, " ", 3)
         end
         require("track.telescope")[name]({ query = query, kind = kind })
      end, { nargs = "*", desc = "Search pages by " .. scope .. " with Telescope (--kind record or journal)" })
   end

   register("files", function()
      require("track.telescope").files()
   end, { desc = "Find readable editor-view files with Telescope" })

   for _, order in ipairs({ "created", "opened" }) do
      local name = "recent_" .. order
      register(name, function()
         if pcall(require, "telescope") then
            require("track.telescope")[name]()
         else
            require("track.recent").show(order)
         end
      end, { desc = "Pick a recently " .. order .. " note in this vault" })
   end

   register("copy_link", function()
      require("track.editor_view").copy_link()
   end, { desc = "Copy the current note wikilink using the vault link format" })

   register("follow", function()
      require("track.follow").follow()
   end, { desc = "Follow the track link under the cursor" })

   register("meta", function()
      require("track.meta").edit()
   end, { desc = "Edit the current note's page metadata (description / OGP cover image) in a popup" })

   register("backlinks", function()
      -- Prefer the Telescope picker (title-led, epoch filename hidden); fall back to the quickfix list,
      -- which uses the note title as the displayed module so titles show without Telescope installed.
      if pcall(require, "telescope") then
         require("track.telescope").backlinks()
      else
         require("track.backlinks").show()
      end
   end, { desc = "Show notes that link to the current note" })

   register("on_this_day", function()
      -- Telescope gives a title-led picker with preview; quickfix keeps the
      -- command useful in minimal Neovim installations.
      if pcall(require, "telescope") then
         require("track.telescope").on_this_day()
      else
         require("track.on_this_day").show()
      end
   end, { desc = "Show notes worked on the current daily journal's date" })

   register("links", function()
      require("track.links").show()
   end, { desc = "Show links from the current note" })

   register("graph", function()
      require("track.graph").show()
   end, { desc = "Show a local note graph around the current note" })

   register("comment", function(opts)
      local passages = require("track.passages")
      local buf = vim.api.nvim_get_current_buf()
      if opts.args == "retry" then passages.retry(buf)
      elseif opts.args == "reattach" then passages.list(buf, true)
      elseif opts.range > 0 then passages.add(buf)
      else passages.list(buf) end
   end, { range = true, nargs = "?", desc = "Comment on selected text or open threads" })
   register("include_toggle", function()
      require("track.include").toggle()
   end, { desc = "Expand or truncate the ![[...]] include under the cursor" })

   register("today", function()
      require("track.journal").open(0)
   end, { desc = "Open today's journal note" })

   register("yesterday", function()
      require("track.journal").open(-1)
   end, { desc = "Open yesterday's journal note" })

   register("tomorrow", function()
      require("track.journal").open(1)
   end, { desc = "Open tomorrow's journal note" })

   register("journal", function(opts)
      require("track.journal").open(tonumber(opts.args) or 0)
   end, { nargs = "?", desc = "Open the journal note at a day offset (default 0)" })

   register("journals", function(opts)
      require("track.journal").pick(opts.fargs)
   end, { nargs = "*", desc = "Pick an existing daily journal, optionally within an inclusive date range" })

   -- No command creates a vault root implicitly any more, so the editor needs a way to say "yes, here".
   -- It reports the path it initialized: if the configured vault_dir holds a typo, seeing the wrong
   -- directory named back is the moment to notice, before notes start landing in it.
   register("init", function()
      local data, err = client.run_json({ "init" })
      if not data then
         vim.notify("track: " .. tostring(err), vim.log.levels.ERROR)
         return
      end
      local created = data.created or {}
      if #created == 0 then
         vim.notify("track: " .. tostring(data.vault) .. " is already a vault", vim.log.levels.INFO)
         return
      end
      vim.notify(
         string.format("track: initialized %s (%d directories)", tostring(data.vault), #created),
         vim.log.levels.INFO
      )
   end, { desc = "Create the vault directory layout for the configured vault" })

   register("reindex", function()
      vim.ui.select({ "Delete and rebuild index", "Cancel" }, { prompt = "Delete and rebuild the track index cache?" }, function(choice)
         if choice ~= "Delete and rebuild index" then
            return
         end
         local data, err = client.run_json({ "reindex", "--full" })
         if not data then
            vim.notify("track: " .. tostring(err), vim.log.levels.ERROR)
            return
         end
         vim.notify(
            string.format(
               "track: reindexed %d notes, deleted %d stale rows, %d links",
               data.indexed or 0,
               data.deleted or 0,
               data.links or 0
            ),
            vim.log.levels.INFO
         )
      end)
   end, { desc = "Delete and rebuild the track SQLite index after confirmation" })

   register("keywords", function()
      local data, err = client.run_json({ "keywords" })
      if not data then
         vim.notify("track: " .. tostring(err), vim.log.levels.ERROR)
         return
      end
      local lines = {}
      for _, k in ipairs(data.keywords or {}) do
         lines[#lines + 1] = string.format("%s\t->\t%s\t(%s)", k.term, k.path, k.kind)
      end
      if #lines == 0 then
         lines = { "(no keywords)" }
      end
      util.open_scratch("track://keywords", "text", table.concat(lines, "\n"))
   end, { desc = "List the track link keyword dictionary" })

   cmd("Track", handle_track, {
      nargs = "*",
      range = true,
      complete = complete_track,
      desc = "Run a track subcommand",
   })
end

return M
