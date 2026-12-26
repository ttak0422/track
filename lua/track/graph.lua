-- The list owns the cursor and normal Vim motions. The drawing is a
-- non-focusable float beside it, so scrolling never moves the graph.
local api = vim.api
local client = require("track.client")
local canvas = require("track.graph_canvas")
local ns = api.nvim_create_namespace("track_graph")
local M = {}

local function neighborhood(graph)
   local by_id = {}
   for _, node in ipairs(graph.nodes) do
      node.title = vim.trim(node.title or ""):gsub("%c", " ")
      if node.title == "" then node.title = "#" .. node.note_id end
      node.links = {}
      by_id[node.note_id] = node
   end
   local center = by_id[graph.center_id]
   if not center then return end
   for _, edge in ipairs(graph.edges) do
      local source = by_id[edge.source_id]
      if source and source.note_id ~= edge.target_id then source.links[edge.target_id] = true end
   end

   local nodes = {}
   for _, node in ipairs(graph.nodes) do
      local incoming, outgoing = node.links[center.note_id], center.links[node.note_id]
      if incoming or outgoing then
         node.arrow = incoming and (outgoing and "↔" or "←") or "→"
         nodes[#nodes + 1] = node
      end
   end
   table.sort(nodes, function(a, b)
      if a.title == b.title then return a.note_id < b.note_id end
      return a.title < b.title
   end)
   return { center = center, nodes = nodes }
end

local function scratch(name)
   local buf = api.nvim_create_buf(false, true)
   api.nvim_buf_set_name(buf, name)
   vim.bo[buf].bufhidden = "wipe"
   vim.bo[buf].undolevels = -1
   vim.bo[buf].modifiable = false
   return buf
end

local function replace(buf, lines)
   vim.bo[buf].modifiable = true
   api.nvim_buf_set_lines(buf, 0, -1, false, lines)
   vim.bo[buf].modifiable = false
end

local function geometry()
   local width = math.max(3, math.min(136, math.floor(vim.o.columns * 0.92)))
   local height = math.max(1, math.min(32, vim.o.lines - 4, math.floor(vim.o.lines * 0.78)))
   local row = math.max(0, math.floor((vim.o.lines - height - 2) / 2))
   local col = math.floor((vim.o.columns - width) / 2)
   local wide = api.nvim_strwidth("─") > 1
   local list = {
      relative = "editor", row = row, col = col, width = width - 2, height = height,
      border = wide and { "+", "-", "+", "|" } or "rounded", footer = " Enter open  q close ",
   }
   if width < 48 or height < 6 then return list end

   -- Join the two borders into one frame.
   list.width = math.max(18, math.min(36, math.floor(width * 0.31)))
   list.footer = " j/k move  / find "
   if not wide then list.border = { "╭", "─", "┬", "│", "┴", "─", "╰", "│" } end
   local map = {
      relative = "editor", row = row, col = col + list.width + 2,
      width = width - list.width - 3, height = height, focusable = false,
      border = wide and { "", "-", "+", "|", "+", "-", "", "" }
         or { "", "─", "╮", "│", "╯", "─", "", "" },
      footer = width >= 64 and " Enter open  c center  h back  q close " or " Enter open  q close ",
   }
   return list, map
end

local function float(buf, config)
   config.style = "minimal"
   local win = api.nvim_open_win(buf, config.focusable ~= false, config)
   vim.wo[win].wrap = false
   vim.wo[win].foldenable = false
   vim.wo[win].signcolumn = "no"
   return win
end

-- Neovim truncates long titles on the left, hiding the page range.
local function set_title(win, text)
   local width = api.nvim_win_get_width(win)
   if api.nvim_strwidth(text) > width then
      text = vim.fn.printf("%.*S…", math.max(1, width - api.nvim_strwidth("…")), text)
   end
   api.nvim_win_set_config(win, { title = text })
end

function M.show()
   local origin = api.nvim_get_current_win()
   local path = api.nvim_buf_get_name(0)
   if path == "" or vim.bo.buftype ~= "" then
      vim.notify("track graph: open a note first", vim.log.levels.WARN)
      return
   end

   local buf = scratch("track://graph")
   local config = geometry()
   config.title = " Graph "
   replace(buf, { " Loading…" })
   local win = float(buf, config)
   vim.wo[win].cursorline = true
   local map, drawing, view, cancel, last_row
   local history = {}

   local function has_map()
      return map and api.nvim_win_is_valid(map) and api.nvim_win_get_buf(map) == drawing
   end

   local function close_map()
      if has_map() then api.nvim_win_close(map, true) end
      map, drawing = nil, nil
   end

   local function close()
      if api.nvim_win_is_valid(win) and api.nvim_win_get_buf(win) == buf then
         api.nvim_win_close(win, true)
      end
   end

   local function draw()
      if not view then return end
      local row = api.nvim_win_get_cursor(win)[1]
      if row == last_row then return end
      last_row = row
      local count = #view.nodes
      local title = (" %d/%d "):format(math.min(row, count), count)
      if view.partial then title = " Partial " .. title end
      if not has_map() then return set_title(win, title .. view.center.title .. " ") end
      set_title(win, title)

      local width = api.nvim_win_get_width(map)
      local lines, spans, range = canvas.render(view, row, width, api.nvim_win_get_height(map))
      local heading = " Graph " .. (range and range .. " " or "") .. "· " .. view.center.title
      local node = view.nodes[row]
      if node then
         local pair = heading .. " " .. node.arrow .. " " .. node.title
         if api.nvim_strwidth(pair) < width then heading = pair end
      end
      set_title(map, heading .. " ")
      api.nvim_buf_clear_namespace(drawing, ns, 0, -1)
      replace(drawing, lines)
      for _, span in ipairs(spans) do
         api.nvim_buf_set_extmark(drawing, ns, span.row, span.first, {
            end_col = span.last, hl_group = span.hl,
         })
      end
   end

   local function layout()
      local left, right = geometry()
      api.nvim_win_set_config(win, left)
      if not right then
         close_map()
      elseif has_map() then
         api.nvim_win_set_config(map, right)
      else
         drawing = scratch("track://graph/map")
         map = float(drawing, right)
      end
      last_row = nil
      draw()
   end

   local function selected()
      return view and view.nodes[api.nvim_win_get_cursor(win)[1]]
   end

   local function load(target, select_id, back)
      if cancel then return end
      cancel = client.run_json_async({ "graph", "--path", target }, function(data, err)
         cancel = nil
         if not api.nvim_win_is_valid(win) or api.nvim_win_get_buf(win) ~= buf then return end
         local next_view = data and data.graph and neighborhood(data.graph)
         if not next_view then
            if not view then close() end
            vim.notify("track graph: " .. (err or "note is not indexed; run :Track reindex"), vim.log.levels.WARN)
            return
         end
         if back then
            table.remove(history)
         elseif view then
            history[#history + 1] = { path = view.center.path, id = next_view.center.note_id }
         end
         view = next_view
         view.partial = data.read_state and data.read_state.partial
         local lines, row = {}, 1
         for i, node in ipairs(view.nodes) do
            lines[i] = " " .. node.arrow .. " " .. node.title
            if node.note_id == select_id then row = i end
         end
         if #lines == 0 then lines[1] = " No linked notes" end
         replace(buf, lines)
         api.nvim_win_set_cursor(win, { row, 0 })
         last_row = nil
         draw()
      end)
   end

   api.nvim_create_autocmd("CursorMoved", { buffer = buf, callback = draw })
   api.nvim_create_autocmd("VimResized", { buffer = buf, callback = layout })
   api.nvim_create_autocmd("WinLeave", { buffer = buf, callback = function()
      vim.schedule(close)
   end })
   api.nvim_create_autocmd("BufWipeout", { buffer = buf, once = true, callback = function()
      if cancel then cancel() end
      close_map()
   end })

   local function key(lhs, fn, description)
      vim.keymap.set("n", lhs, fn, { buffer = buf, desc = "track graph: " .. description })
   end
   key("q", close, "close")
   key("<Esc>", close, "close")
   key("c", function()
      local node = selected()
      if node then load(node.path, view.center.note_id) end
   end, "center on the selected note")
   key("h", function()
      local prev = history[#history]
      if prev then load(prev.path, prev.id, true) end
   end, "return to the previous center")
   key("<CR>", function()
      local node = selected()
      if not node then return end
      close()
      if api.nvim_win_is_valid(origin) then
         api.nvim_set_current_win(origin)
         require("track.editor_view").open(node.path)
      end
   end, "open the selected note")
   layout()
   load(path)
end

return M
