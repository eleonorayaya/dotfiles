local settings = {
  ["interface.appearance.scheme"] = "light",
  ["interface.appearance.style"] = "glass",
  ["interface.appearance.tint"] = true,
  ["interface.appearance.glass"] = false,
  ["interface.toolbar.layout"] = "left",
  ["interface.toolbar.auto_hide_toolbar"] = "always_show",
  ["interface.panes.density"] = "comfortable",
  ["interface.panes.headers"] = "always_show",
  ["interface.active_panes.active_border"] = true,
  ["interface.active_panes.active_border_color"] = "accent",
  ["interface.active_panes.fade"] = "both",
  ["interface.active_panes.inactive_window"] = true,
  ["interface.app_icon.show_app_icon"] = "dock_and_menu_bar",
  ["notifications.overview.position"] = "bottom_left",
  ["themes.dark.palette"] = "heliotrope-haze",
  ["terminal.selection.copy_on_select"] = true,
  ["terminal.colors.palette"] = true,
}

for name, value in pairs(settings) do
  rex.client.queue("client.setting." .. name, { value = value })
end
