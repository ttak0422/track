-- Use the real Markdown buffer so input methods, undo and file writes stay native.
local client = require("track.client")
local M = {}
local ns = vim.api.nvim_create_namespace("track.passages")

local function call(buf, action, args)
   local cmd = { "comment", action, "--path", vim.api.nvim_buf_get_name(buf) }
   vim.list_extend(cmd, args or {})
   local result, err = client.run_json(cmd)
   if not result then vim.notify(err, vim.log.levels.ERROR) end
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
   local start = vim.api.nvim_buf_get_offset(buf, a[1]-1) + a[2]
   local finish = vim.api.nvim_buf_get_offset(buf, b[1]-1) + math.min(#line,b[2]+len)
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

function M.list(buf, reattach)
   local state = call(buf, "list")
   if not state then return end
   vim.ui.select(state.threads, {
      prompt = "Comments", format_item = function(t)
         return (t.resolved and "✓ " or "") .. t.passage.quote .. " — " .. t.messages[1].body
      end,
   },function(t)
      if not t then return end
      if reattach then return M.add(buf,t) end
      local lines = { t.passage.quote }
      for _, msg in ipairs(t.messages) do table.insert(lines, msg.body) end
      vim.notify(table.concat(lines,"\n\n"))
      vim.ui.select(t.resolved and {"reopen"} or {"reply","resolve"},{prompt="Thread"},function(action)
         if not action then return end
         local args = {"--thread",t.id}
         if action ~= "reply" then return write(buf,action,args,state.revision) end
         vim.ui.input({prompt="Reply: "},function(body)
            if body then
               vim.list_extend(args,{"--body",body})
               write(buf,action,args,state.revision)
            end
         end)
      end)
   end)
end

function M.render()
   local buf = vim.api.nvim_get_current_buf()
   local previous = vim.b[buf].track_render
   if previous then
      vim.api.nvim_buf_clear_namespace(buf, ns, 0, -1)
      vim.api.nvim_del_augroup_by_name("TrackRender" .. buf)
      for _, win in ipairs(vim.fn.win_findbuf(buf)) do
         local saved = previous[tostring(win)] or previous.initial
         vim.wo[win][0].conceallevel = saved.level
         vim.wo[win][0].concealcursor = saved.cursor
      end
      vim.b[buf].track_render = nil
      return
   end

   local group = vim.api.nvim_create_augroup("TrackRender" .. buf, { clear = true })
   local saved = { initial = { level = vim.wo.conceallevel, cursor = vim.wo.concealcursor } }
   local function reveal_cursor_line()
      for _, win in ipairs(vim.fn.win_findbuf(buf)) do
         local opts = vim.wo[win][0]
         local key = tostring(win)
         if not saved[key] then
            -- New splits inherit the source window's active render options.
            saved[key] = vim.b[buf].track_render and opts.conceallevel == 2 and opts.concealcursor == "" and saved.initial
               or { level = opts.conceallevel, cursor = opts.concealcursor }
         end
         -- Neovim reveals the source on the cursor line in every mode.
         opts.conceallevel, opts.concealcursor = 2, ""
      end
      vim.b[buf].track_render = saved
   end
   reveal_cursor_line()
   vim.api.nvim_create_autocmd({ "BufWinEnter", "WinEnter" }, {
      group = group, buffer = buf, callback = reveal_cursor_line,
   })
   vim.api.nvim_set_hl(0, "TrackStrike", { default = true, strikethrough = true })
   local function paint()
      vim.api.nvim_buf_clear_namespace(buf,ns,0,-1)
      local fence
      for i, line in ipairs(vim.api.nvim_buf_get_lines(buf,0,-1,false)) do
         local function mark(a,b,hl)
            if b <= a then return end
            local opts={end_col=b,hl_group=hl}
            if not hl then opts.conceal="" end
            vim.api.nvim_buf_set_extmark(buf,ns,i-1,a,opts)
         end
         local delimiter=line:match("^%s*([~`][~`][~`]+)")
         if delimiter then
            if not fence then fence=delimiter elseif delimiter==fence then fence=nil end
         elseif not fence then
            local heading=line:match("^#+%s+")
            if heading then mark(0,#heading); mark(#heading,#line,"Title") end
            for a, text, b in line:gmatch("()%*%*([^*]+)%*%*()") do
               mark(a-1,a+1); mark(a+1,a+1+#text,"Bold"); mark(b-3,b-1)
            end
            for a, delimiter, text, b in line:gmatch("()(~~?)([^~]+)%2()") do
               local width = #delimiter
               if line:sub(a - 1, a - 1) ~= "~" and line:sub(b, b) ~= "~"
                  and not text:match("^%s") and not text:match("%s$") then
                  mark(a - 1, a - 1 + width)
                  mark(a - 1 + width, b - 1 - width, "TrackStrike")
                  mark(b - 1 - width, b - 1)
               end
            end
            for a, text, b in line:gmatch("()%[%[([^%]]+)%]%]()") do
               local from=a+1+(text:find("|",1,true) or 0)
               mark(a-1,from); mark(from,b-3,"Underlined"); mark(b-3,b-1)
            end
         end
      end
   end
   vim.api.nvim_create_autocmd({"TextChanged","TextChangedI"},{group=group,buffer=buf,callback=paint})
   paint()
end
return M
