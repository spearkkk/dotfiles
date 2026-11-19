on terminal_row(w, t, field_separator)
  tell application "Ghostty"
    set device_path to tty of t
    if device_path is "" then return ""
    return (id of w) & field_separator & (id of t) & field_separator & device_path & linefeed
  end tell
end terminal_row

on run argv
  if application "Ghostty" is not running then error "Ghostty is not running. Open a tmux terminal in Ghostty first."
  set operation to item 1 of argv
  set field_separator to ASCII character 9
  tell application "Ghostty"
    if operation is "list" then
      set rows to ""
      if (count of windows) is 0 then return rows
      set front_id to id of front window
      repeat with pass_index from 1 to 2
        repeat with w in windows
          set is_front to (id of w is front_id)
          if (pass_index is 1 and is_front) or (pass_index is 2 and not is_front) then
            set preferred_ids to {}
            set current_tab to selected tab of w
            if current_tab is not missing value then
              set current_terminal to focused terminal of current_tab
              if current_terminal is not missing value then
                set preferred_ids to {id of current_terminal}
                set rows to rows & my terminal_row(w, current_terminal, field_separator)
              end if
              repeat with t in terminals of current_tab
                if (id of t) is not in preferred_ids then
                  set end of preferred_ids to id of t
                  set rows to rows & my terminal_row(w, t, field_separator)
                end if
              end repeat
            end if
            repeat with t in terminals of w
              if (id of t) is not in preferred_ids then set rows to rows & my terminal_row(w, t, field_separator)
            end repeat
          end if
        end repeat
      end repeat
      return rows
    else if operation is "focus" then
      set w to first window whose id is item 2 of argv
      set t to first terminal of w whose id is item 3 of argv
      focus t
      activate window w
      activate
      return (id of w) & linefeed & (id of t) & linefeed & (tty of t)
    else
      error "Unsupported Ghostty operation"
    end if
  end tell
end run
