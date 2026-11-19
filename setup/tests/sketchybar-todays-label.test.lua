local repo_root = assert(os.getenv("REPO_ROOT"), "REPO_ROOT is required")
package.path = repo_root .. "/home/.config/sketchybar/?.lua;" .. package.path
local utils = require("lib.utils")

local function cells(s)
  local n = 0
  for _, cp in utf8.codes(s) do
    local wide = (cp >= 0x1100 and cp <= 0x11FF) or (cp >= 0x3000 and cp <= 0x30FF)
      or (cp >= 0x4E00 and cp <= 0x9FFF) or (cp >= 0xAC00 and cp <= 0xD7AF)
      or (cp >= 0xFF00 and cp <= 0xFF60)
    n = n + (wide and 2 or 1)
  end
  return n
end

assert(utils.fit_cells("10:30  Standup", 45) == "10:30  Standup", "short text unchanged, no padding")
assert(utils.fit_cells("12345", 5) == "12345", "exact fit has no ellipsis")
assert(utils.fit_cells("1234567890", 5) == "1234…", "ascii truncated with ellipsis")
assert(utils.fit_cells("팀미팅회의", 6) == "팀미…", "hangul counts two cells")
assert(utils.fit_cells("会議の予定です", 7) == "会議の…", "japanese counts two cells")
for _, text in ipairs({
  "10:30  팀 미팅 Sprint planning 会議 review",
  "10:30  Quarterly business review with the leadership team",
  "10:30  週次の定例ミーティングと振り返り会議",
  "10:30  ｆｕｌｌｗｉｄｔｈ ＡＢＣ ＤＥＦ ＧＨＩ ＪＫＬ",
}) do
  local out = utils.fit_cells(text, 45)
  assert(utf8.len(out), "valid utf8: " .. text)
  assert(cells(out) <= 45, "within budget: " .. out)
end
print("ok")
