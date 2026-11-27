-- The comments of a buffer that Neovim highlights with treesitter.
local M = {}

local function is_comment(capture)
  return capture == 'comment' or vim.startswith(capture, 'comment.')
end

-- treesitter(bufnr, first, last) returns the comments of the lines first to
-- last (1-based, inclusive), one string for each line, or nil when the
-- buffer is not highlighted with treesitter. The comments of a line are
-- split by "\31" (as autoload/goda_voicevox.vim).
function M.treesitter(bufnr, first, last)
  if not vim.treesitter.highlighter.active[bufnr] then
    return nil
  end
  local ok, parser = pcall(vim.treesitter.get_parser, bufnr)
  if not ok or not parser then
    return nil
  end
  local srow, erow = first - 1, last - 1
  parser:parse({ srow, erow + 1 })
  local lines = vim.api.nvim_buf_get_lines(bufnr, srow, erow + 1, false)

  -- ranges[row] are the byte ranges {start, end} of the comments on row.
  local ranges = {}
  parser:for_each_tree(function(tree, ltree)
    local query = vim.treesitter.query.get(ltree:lang(), 'highlights')
    if not query then
      return
    end
    for id, node in query:iter_captures(tree:root(), bufnr, srow, erow + 1) do
      if is_comment(query.captures[id]) then
        local sr, sc, er, ec = node:range()
        for row = math.max(sr, srow), math.min(er, erow) do
          local line = lines[row - srow + 1]
          local s = row == sr and sc or 0
          local e = row == er and ec or #line
          if e > s then
            ranges[row] = ranges[row] or {}
            table.insert(ranges[row], { s, e })
          end
        end
      end
    end
  end)

  local out = {}
  for i, line in ipairs(lines) do
    local rs = ranges[srow + i - 1] or {}
    table.sort(rs, function(a, b) return a[1] < b[1] end)
    -- A comment can be captured more than once (by injections and nested
    -- captures): what was taken already is skipped.
    local parts, taken = {}, 0
    for _, r in ipairs(rs) do
      local s = math.max(r[1], taken)
      if r[2] > s then
        table.insert(parts, line:sub(s + 1, r[2]))
        taken = r[2]
      end
    end
    out[i] = table.concat(parts, '\31')
  end
  return out
end

return M
