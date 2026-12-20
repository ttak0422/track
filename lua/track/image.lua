-- Read PNG bytes from the desktop clipboard. Track owns asset naming and
-- Markdown destinations, including collisions when pasting twice in a second.
local api, uv = vim.api, vim.uv
local edit = require("track.note_edit")
local M = {}

local mac_png = [[
ObjC.import('AppKit')
const img = $.NSImage.alloc.initWithPasteboard($.NSPasteboard.generalPasteboard)
if (img.isNil()) throw Error('No clipboard image')
const bitmap = $.NSBitmapImageRep.imageRepWithData(img.TIFFRepresentation)
const png = bitmap.representationUsingTypeProperties($.NSBitmapImageFileTypePNG, $({}))
$.NSFileHandle.fileHandleWithStandardOutput.writeData(png)
]]

local windows_png = [[
Add-Type -AssemblyName System.Windows.Forms
$image = [Windows.Forms.Clipboard]::GetImage()
if (!$image) { exit 1 }
$stream = New-Object System.IO.MemoryStream
$image.Save($stream, [Drawing.Imaging.ImageFormat]::Png)
$stream.WriteTo([Console]::OpenStandardOutput())
]]

local function provider()
   if vim.fn.has("mac") == 1 then
      if vim.fn.executable("pngpaste") == 1 then return { "pngpaste", "-" } end
      return { "osascript", "-l", "JavaScript", "-e", mac_png }
   elseif vim.fn.has("win32") == 1 then
      return { "powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-Command", windows_png }
   elseif vim.env.WAYLAND_DISPLAY and vim.fn.executable("wl-paste") == 1 then
      return { "wl-paste", "--no-newline", "--type", "image/png" }
   elseif vim.fn.executable("xclip") == 1 then
      return { "xclip", "-selection", "clipboard", "-t", "image/png", "-o" }
   end
end

local function import(bytes, vault)
   local dir, err = uv.fs_mkdtemp(vim.fn.tempname() .. ".XXXXXX")
   if not dir then return nil, err end
   local file = vim.fs.joinpath(dir, os.date("image-%Y%m%d-%H%M%S.png"))
   local fd, open_err = uv.fs_open(file, "wx", 384)
   if not fd then
      uv.fs_rmdir(dir)
      return nil, open_err
   end
   local count, write_err = uv.fs_write(fd, bytes, 0)
   uv.fs_close(fd)
   local data
   if count == #bytes then
      data, err = require("track.client").run_json({ "asset", "import", "--file", file }, nil, { TRACK_VAULT = vault })
   else
      err = write_err or "incomplete clipboard image"
   end
   uv.fs_unlink(file)
   uv.fs_rmdir(dir)
   return data, err
end

function M.paste()
   local source, err = edit.capture()
   if not source then return vim.notify("track: " .. err, vim.log.levels.WARN) end
   local cmd = provider()
   if not cmd then return vim.notify("track: install wl-paste or xclip to paste images", vim.log.levels.WARN) end
   local pos = api.nvim_win_get_cursor(0)
   local ok, failure = pcall(vim.system, cmd, { text = false, timeout = 5000 }, vim.schedule_wrap(function(result)
      local bytes = result.stdout or ""
      if result.code ~= 0 or bytes:sub(1, 8) ~= "\137PNG\r\n\026\n" then
         return vim.notify("track: could not read a PNG image from the clipboard", vim.log.levels.WARN)
      end
      local ready, reason = edit.check(source)
      if not ready then return vim.notify("track: " .. reason, vim.log.levels.WARN) end
      local data, problem = import(bytes, source.vault)
      if not data then return vim.notify("track: " .. tostring(problem), vim.log.levels.ERROR) end
      local row, col = pos[1] - 1, pos[2]
      api.nvim_buf_set_text(source.buf, row, col, row, col, { "![](" .. data.ref .. ")" })
   end))
   if not ok then vim.notify("track: " .. tostring(failure), vim.log.levels.ERROR) end
end

return M
