-- Share the same Markdown boundaries between link decoration and Enter.
local M = {}

-- A row is fenced when it starts or ends inside a fence. Shorter runs and
-- markers of the other kind cannot close it.
function M.next_fence(fence, line)
   local marks, rest = line:match("^%s*(```+)%s*(.*)$")
   if not marks then marks, rest = line:match("^%s*(~~~+)%s*(.*)$") end
   if not fence then return marks end
   if marks and rest == "" and vim.startswith(marks, fence) then return nil end
   return fence
end

function M.fenced_rows(buf)
   local lines = vim.api.nvim_buf_get_lines(buf, 0, -1, false)
   local rows, fence = {}, nil
   for i, line in ipairs(lines) do
      local before = fence
      fence = M.next_fence(fence, line)
      if before or fence then rows[i - 1] = true end
   end
   return rows, lines
end

function M.heading(line)
   local marks = line:match("^%s*(#+)[ \t]+%S")
   return marks and #marks <= 6
end

-- Match the inline-tag grammar in internal/track/note/tags.go. Mask code
-- without moving the cursor's one-based UTF-8 byte column.
function M.tag_at(line, col)
   local text = line:gsub("`[^`]*`", function(code) return (" "):rep(#code) end)
   local from = 1
   while true do
      local first, last = text:find("#[%a_][%w_%-]*", from)
      if not first or first > col then return end
      while true do
         local _, segment = text:find("^/[%w_%-]+", last + 1)
         if not segment then break end
         last = segment
      end
      if col <= last and not text:sub(first - 1, first - 1):match("[%w_#]") then
         return text:sub(first, last)
      end
      from = last + 1
   end
end

return M
