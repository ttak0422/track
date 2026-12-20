-- An asynchronous Telescope finder for the CLI's whole-document JSON search.
local client = require("track.client")
local M = {}

function M.new(opts)
   local self = { status = "idle", prompt = nil, result_count = nil }
   local generation, closed, cancel_search = 0, false, nil
   local cancels, owned = {}, {}
   local function cancel_all()
      if cancel_search then cancel_search(); cancel_search = nil end
      for _, cancel in pairs(cancels) do if cancel then cancel() end end
      cancels = {}
   end
   function self:close()
      if closed then return end
      closed = true
      generation = generation + 1
      cancel_all()
   end
   -- Telescope may reuse a cached picker after calling close(). Keep completed
   -- cached entries usable, but retry interrupted searches and failed reads.
   function self:reopen(prompt)
      local retry = self.summary and (self.summary.partial or self.summary.skipped > 0)
      local refresh = closed and (self.status ~= "ok" or retry or self.prompt ~= vim.trim(prompt or ""))
      if refresh then self.status, self.summary = "pending", nil end
      closed = false
      return refresh
   end
   function self:can_select(prompt)
      return not closed and self.status == "ok" and self.prompt == vim.trim(prompt or "")
   end
   function self:owns(entry)
      return entry ~= nil and owned[entry] == true
   end
   local function find(_, prompt, process_result, process_complete)
      closed = false
      generation = generation + 1
      owned = {}
      local current = generation
      cancel_all()
      local query = vim.trim(prompt or "")
      self.prompt, self.status, self.result_count = query, "pending", nil
      self.summary = nil
      local function live() return not closed and current == generation end
      local function finish_error(err)
         if not live() then return end
         self.status = "error"
         if not opts.is_current or opts.is_current(query) then
            vim.notify("track: " .. tostring(err), vim.log.levels.ERROR)
         end
         process_complete()
      end
      if query == "" then
         self.status, self.result_count = "ok", 0
         process_complete()
         return
      end
      cancel_search = client.run_json_async({ "search", "--scope", opts.scope, "--query", query, "--limit", tostring(opts.limit or 100) }, function(data, err)
         if not live() then return end
         cancel_search = nil
         if not data then finish_error(err); return end
         if type(data) ~= "table" or not vim.islist(data.results) then
            finish_error("invalid search results")
            return
         end
         local results = data.results
         local count, seen = #results, 0
         for key, result in pairs(results) do
            seen = seen + 1
            if type(key) ~= "number" or key < 1 or key % 1 ~= 0 or key > count
               or type(result) ~= "table" or type(result.path) ~= "string" or result.path == "" then
               finish_error("invalid search result")
               return
            end
         end
         if seen ~= count then finish_error("invalid search results"); return end
         local started, running, finished = 0, 0, 0
         local paths, pumping = {}, false
         local partial = (type(data.read_state) == "table" and data.read_state.partial == true)
            or (type(data.partial) == "table" and #data.partial > 0)
            or (type(data.unavailable) == "table" and #data.unavailable > 0)
         local summary = { partial = partial, truncated = data.truncated == true, skipped = 0, count = count }
         local pump
         local function done()
            if not live() then return end
            -- A broken alias can hide one note. Keep verified entries in CLI
            -- rank order, even when the path callbacks finish out of order.
            local shown = 0
            for i, result in ipairs(results) do
               if paths[i] then
                  local ok, entry = pcall(opts.entry_maker, result, paths[i])
                  if not ok or not entry then
                     finish_error("invalid search entry: " .. tostring(entry))
                     return
                  end
                  shown = shown + 1
                  entry.index = shown
                  owned[entry] = true
                  if process_result(entry) then return end
               end
            end
            if summary.partial or summary.truncated or summary.skipped > 0 then
               self.summary = summary
            end
            self.status = shown == 0 and summary.skipped > 0 and "error" or "ok"
            self.result_count = shown
            process_complete()
         end
         pump = function()
            if not live() or pumping then return end
            pumping = true
            while running < 4 and started < count and live() do
               started = started + 1
               local i = started
               running = running + 1
               local completed = false
               local function resolved(path, resolve_err)
                  if completed or not live() then return end
                  completed = true
                  cancels[i] = nil
                  running, finished = running - 1, finished + 1
                  if not path then
                     summary.skipped = summary.skipped + 1
                     summary.error = summary.error or resolve_err or "could not resolve editor path"
                  end
                  paths[i] = path
                  if finished == count then done() elseif not pumping then pump() end
               end
               local ok, cancel = pcall(function()
                  return require("track.editor_view").preferred_async(results[i].path or "", resolved)
               end)
               if not ok then resolved(nil, tostring(cancel))
               elseif not completed then cancels[i] = cancel end
            end
            pumping = false
            if count == 0 then done() end
         end
         pump()
      end)
   end
   return setmetatable(self, { __call = find })
end

return M
