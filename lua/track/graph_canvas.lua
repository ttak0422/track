-- Draw a local graph in terminal cells. Each Braille character holds two
-- columns of four dots. Node and label positions stay in display cells.
local api = vim.api
local M = {}

local glyphs = {}
for i = 1, 255 do glyphs[i] = vim.fn.nr2char(0x2800 + i) end
local dots = { { 1, 2, 4, 64 }, { 8, 16, 32, 128 } }

-- Fill ellipses from outside in. Leave a row between rings and stagger
-- their starting angles to separate spokes. The list always contains every
-- neighbor, even when the drawing has to follow it one page at a time.
local function positions(width, height, count)
   local cx, cy = math.floor(width / 2), math.floor(height / 2)
   local points = { [0] = { x = cx, y = cy } }
   local rx = count <= 10 and math.floor(width * 0.28) or cx - 3
   local ry = math.min(rx, math.floor((height - 3) / 2))
   for r = ry, 1, -2 do
      local radius = rx * r / ry
      local slots = math.min(count - #points, math.floor(math.min(radius / 2, r) * 4))
      if slots < 1 then break end
      local phase = slots == 1 and 0 or (slots == 2 and 0.2 or 0.5)
      for i = 0, slots - 1 do
         local angle = math.pi + (i + phase) * 2 * math.pi / slots
         points[#points + 1] = {
            x = math.floor(cx + radius * math.cos(angle) + 0.5),
            y = math.floor(cy + r * math.sin(angle) + 0.5),
         }
      end
   end
   return points
end

-- Try a few quadratic Bézier arcs. A line running through an unrelated
-- dot suggests a link that doesn't exist, so route around it if possible.
local spokes = { 0, 0.3, -0.3, 0.6, -0.6 }
local arcs = { 0.35, -0.35, 0.7, -0.7, 0 }
local function connect(rows, width, a, b, bends, active)
   local dx, dy = (b.x - a.x) * 2, (b.y - a.y) * 4
   local steps = math.max(math.abs(dx), math.abs(dy))
   local function trace(bend, draw)
      local cost = 0
      for i = 1, steps - 1 do
         local t = i / steps
         local offset = bend * t * (1 - t)
         local x = math.floor(a.x * 2 + 1 + dx * t - dy * offset)
         local y = math.floor(a.y * 4 + 2 + dy * t + dx * offset)
         local col, row = math.floor(x / 2), math.floor(y / 4)
         if not rows[row] or col < 0 or col >= width then return math.huge end
         local cell = rows[row][col]
         if cell and cell.text then
            if cell ~= rows[a.y][a.x] and cell ~= rows[b.y][b.x] then cost = cost + steps end
         elseif draw then
            cell = cell or { mask = 0, hl = "Comment" }
            cell.mask = bit.bor(cell.mask, dots[x % 2 + 1][y % 4 + 1])
            if active then cell.hl = "DiagnosticInfo" end
            rows[row][col] = cell
         elseif cell then
            cost = cost + 1
         end
      end
      return cost
   end
   local best, cost = 0, math.huge
   for _, bend in ipairs(bends) do
      local score = trace(bend, false)
      if score < cost then best, cost = bend, score end
      if cost == 0 then break end
   end
   trace(best, true)
end

-- Never put a title over a node, another title, or a link. A title that
-- cannot fit is still searchable in full in the adjacent list.
local function label(rows, width, point, title, hl)
   local size = api.nvim_strwidth(title)
   local function place(x, y)
      local row = rows[y]
      if not row or x < 0 or x + size > width then return false end
      for col = x - 1, x + size do
         if row[col] then return false end
      end
      row[x] = { text = title, hl = hl }
      for col = x + 1, x + size - 1 do row[col] = { text = "" } end
      return true
   end
   local x, y = point.x, point.y
   local left, right = x - size - 1, x + 2
   if x >= width / 2 then left, right = right, left end
   if place(left, y) or place(right, y) then return end
   local middle = math.max(0, math.min(width - size, x - math.floor(size / 2)))
   if not place(middle, y - 1) then place(middle, y + 1) end
end

-- Only highlights use byte offsets. Do this conversion once, after layout.
local function encode(rows, width, height)
   local lines, highlights = {}, {}
   for y = 0, height - 1 do
      local line, bytes, span = {}, 0
      for x = 0, width - 1 do
         local cell = rows[y][x]
         local text = cell and (cell.text or glyphs[cell.mask]) or " "
         if cell and cell.hl then
            if not span or span.hl ~= cell.hl or span.last ~= bytes then
               span = { row = y, first = bytes, hl = cell.hl }
               highlights[#highlights + 1] = span
            end
            span.last = bytes + #text
         end
         line[#line + 1] = text
         bytes = bytes + #text
      end
      lines[y + 1] = table.concat(line):gsub(" +$", "")
   end
   return lines, highlights
end

function M.render(view, selected, width, height)
   local rows = {}
   for y = 0, height - 1 do rows[y] = {} end
   local points = positions(width, height, #view.nodes)
   local offset = #points > 0 and math.floor((selected - 1) / #points) * #points or 0
   local count = math.min(#points, #view.nodes - offset)
   local focus = selected - offset
   local active = view.nodes[selected]
   local related = {}
   local function mark(i, symbol, hl)
      local p = points[i]
      rows[p.y][p.x] = { text = symbol, hl = hl }
   end
   local wide = api.nvim_strwidth("●") > 1
   mark(0, wide and "#" or "◆", "Title")
   for i = 1, count do
      local node = view.nodes[offset + i]
      if i == focus then
         mark(i, wide and "*" or "●", "IncSearch")
      elseif active.links[node.note_id] or node.links[active.note_id] then
         mark(i, wide and "+" or "◉", "DiagnosticInfo")
         related[i] = true
      else
         mark(i, wide and "o" or "○", "Comment")
      end
   end
   for i = 1, count do
      if #view.nodes <= 10 or i == focus then
         connect(rows, width, points[0], points[i], spokes, i == focus)
      end
   end
   for i = 1, count do
      if related[i] then connect(rows, width, points[focus], points[i], arcs, true) end
   end
   if active then label(rows, width, points[focus], active.title, "DiagnosticInfo") end
   label(rows, width, points[0], view.center.title, "Title")
   for i = 1, count do
      if i ~= focus and (related[i] or #view.nodes <= 10) then
         label(rows, width, points[i], view.nodes[offset + i].title, "NormalFloat")
      end
   end
   local lines, highlights = encode(rows, width, height)
   local range
   if count < #view.nodes then range = ("%d-%d/%d"):format(offset + 1, offset + count, #view.nodes) end
   return lines, highlights, range
end

return M
