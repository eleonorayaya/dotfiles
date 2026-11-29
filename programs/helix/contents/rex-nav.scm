(require "helix/editor.scm")
(require "helix/commands.scm")
(require (prefix-in helix.static. "helix/static.scm"))

(provide rex-nav)

(define jumps
  (hash "left" helix.static.jump_view_left
        "down" helix.static.jump_view_down
        "up" helix.static.jump_view_up
        "right" helix.static.jump_view_right))

(define (rex-nav direction)
  (define before (editor-focus))
  ((hash-ref jumps direction))
  (when (equal? before (editor-focus))
    (run-shell-command (string-append "rex focus " direction))))
