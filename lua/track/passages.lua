-- Use the real Markdown buffer so input methods, undo and file writes stay native.
local client = require("track.client")
local tags = require("track.passage_tags")
local M = {}

local function call(buf, action, args)
   local cmd = { "comment", action, "--path", vim.api.nvim_buf_get_name(buf) }
   vim.list_extend(cmd, args or {})
   local result, err = client.run_json(cmd)
   if result then tags.update(buf, result) else vim.notify(err, vim.log.levels.ERROR) end
   return result
end

local function bytes(buf)
   local eol = vim.bo[buf].fileformat == "dos" and "\r\n" or "\n"
   return table.concat(vim.api.nvim_buf_get_lines(buf, 0, -1, false), eol)
      .. (vim.bo[buf].endofline and eol or "")
end

local function context(buf, start, finish)
   local raw = bytes(buf)
   return { "--start", tostring(start), "--end", tostring(finish), "--etag", vim.fn.sha256(raw):sub(1, 32) }
end

local function write(buf, action, args, rev)
   vim.list_extend(args, { "--expect", tostring(rev), "--operation", vim.fn.sha256(tostring(vim.uv.hrtime()) .. vim.fn.getpid()) })
   vim.b[buf].track_pending_comment = { action, args }
   M.retry(buf)
end

function M.retry(buf)
   local pending = vim.b[buf].track_pending_comment
   if not pending then return end
   if call(buf, pending[1], pending[2]) then
      vim.b[buf].track_pending_comment = nil
      vim.notify("Comment saved")
   end
end

function M.selection(buf)
   local a, b = vim.api.nvim_buf_get_mark(buf, "<"), vim.api.nvim_buf_get_mark(buf, ">")
   if a[1] == 0 or b[1] == 0 or vim.fn.visualmode() ~= "v" then return end
   local line = vim.api.nvim_buf_get_lines(buf, b[1]-1, b[1], false)[1]
   local len = vim.o.selection == "exclusive" and 0 or #vim.fn.strcharpart(line:sub(b[2]+1), 0, 1, true)
   -- The CLI counts on-disk bytes, including both bytes of a CRLF.
   local start, finish = unpack(vim.api.nvim_buf_call(buf, function()
      return { vim.fn.line2byte(a[1])-1 + a[2], vim.fn.line2byte(b[1])-1 + math.min(#line,b[2]+len) }
   end))
   if finish <= start then return end
   return start, finish
end

function M.add(buf, thread)
   local start, finish = M.selection(buf)
   if not start then return vim.notify("Select text in characterwise Visual mode", vim.log.levels.WARN) end
   local state = call(buf, "list")
   if not state then return end
   local args = context(buf, start, finish)
   local function submit(body)
      if not body or not vim.api.nvim_buf_is_valid(buf) then return end
      if thread then vim.list_extend(args, {"--thread",thread.id})
      else vim.list_extend(args, {"--body",body}) end
      local function commit()
         write(buf, thread and "reattach" or "add", args, state.revision)
      end
      if vim.bo[buf].modified then
         vim.api.nvim_create_autocmd("BufWritePost", {buffer=buf, once=true, callback=commit})
         vim.notify("Comment queued for the selected version. Save the note to submit.")
      else commit() end
   end
   if thread then submit("") else vim.ui.input({prompt="Comment: "},submit) end
end

local function show(buf, revision, threads, mode)
   local path = vim.api.nvim_buf_get_name(buf)
   local function current()
      return vim.api.nvim_buf_is_loaded(buf) and vim.api.nvim_buf_get_name(buf) == path
   end
   local function open(t)
      if not t or not current() then return end
      if mode == "reattach" then return M.add(buf,t) end
      local lines = { t.passage.quote }
      for _, msg in ipairs(t.messages) do table.insert(lines, msg.body) end
      vim.notify(table.concat(lines,"\n\n"))
      vim.ui.select(t.resolved and {"reopen"} or {"reply","resolve"},{prompt="Thread"},function(action)
         if not action or not current() then return end
         local args = {"--thread",t.id}
         if action ~= "reply" then return write(buf,action,args,revision) end
         vim.ui.input({prompt="Reply: "},function(body)
            if body and current() then
               vim.list_extend(args,{"--body",body})
               write(buf,action,args,revision)
            end
         end)
      end)
   end
   if mode == "line" and #threads == 1 then return open(threads[1]) end
   local raw = bytes(buf)
   local etag = vim.fn.sha256(raw):sub(1, 32)
   vim.ui.select(threads, {
      prompt = "Comments", format_item = function(t)
         local _, reason = tags.locate(raw, etag, t.passage)
         local label = reason and ("[reattach: " .. reason .. "] ") or ""
         return (t.resolved and "✓ " or "") .. label .. t.passage.quote .. " — " .. t.messages[1].body
      end,
   }, open)
end

function M.list(buf, reattach)
   local state = call(buf, "list")
   if state then show(buf, state.revision, state.threads, reattach and "reattach" or "list") end
end

function M.attach(buf)
   tags.attach(buf, bytes, show)
end

return M
