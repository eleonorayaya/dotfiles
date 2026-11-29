rex.bind("ctrl+b>ctrl+b", "pane.send_key", { key = "ctrl+b" })
rex.bind("ctrl+b>v", "pane.split", { direction = "right" })
rex.bind("ctrl+b>s", "pane.split", { direction = "down" })
rex.bind("ctrl+b>x", "pane.close")
rex.bind("ctrl+b>z", "pane.zoom")
rex.bind("ctrl+b>u", "pane.copy_mode.enter")
rex.bind("ctrl+b>n", "client.tab.new")
rex.bind("ctrl+b>tab", "client.tab.next")
rex.bind("ctrl+b>shift+tab", "client.tab.previous")

rex.mode("resize", { exclusive = true })
rex.bind("ctrl+b>r", "client.mode.enter", { name = "resize" })
rex.bind("resize/h", "pane.resize", { direction = "left" })
rex.bind("resize/j", "pane.resize", { direction = "down" })
rex.bind("resize/k", "pane.resize", { direction = "up" })
rex.bind("resize/l", "pane.resize", { direction = "right" })
rex.bind("resize/=", "pane.balance")

rex.bind("cmd+b", "pane.send_key", { key = "alt+b" })
rex.bind("cmd+p", "pane.send_key", { key = "alt+p" })

local vim_passthrough = { nvim = true, vim = true, vi = true, hx = true }
local vim_keys = { left = "ctrl+h", down = "ctrl+j", up = "ctrl+k", right = "ctrl+l" }

local function basename(s)
  return s and s:match("([^/]+)$")
end

rex.action{
  name  = "vim_nav",
  title = "Focus Pane (Vim-Aware)",
  args  = { direction = "string" },
  run   = function(ctx, args)
    local proc = rex.block.call("com.superlogical.terminal", "process", {})
    local fg = proc and proc.foreground
    if fg and (vim_passthrough[basename(fg.argv0)] or vim_passthrough[basename(fg.name)]) then
      rex.client.queue("pane.send_key", { key = vim_keys[args.direction] })
      return
    end
    rex.client.queue("pane.focus", { direction = args.direction })
  end,
}

rex.bind("ctrl+h", "vim_nav", { direction = "left" })
rex.bind("ctrl+j", "vim_nav", { direction = "down" })
rex.bind("ctrl+k", "vim_nav", { direction = "up" })
rex.bind("ctrl+l", "vim_nav", { direction = "right" })
