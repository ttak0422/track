local telescope = require("telescope")
local track = require("track.telescope")

return telescope.register_extension({
   exports = {
      files = track.files,
      recent_created = track.recent_created,
      recent_opened = track.recent_opened,
      search_title = track.search_title,
      search_body = track.search_body,
      search_templates = track.search_templates,
      backlinks = track.backlinks,
      on_this_day = track.on_this_day,
   },
})
