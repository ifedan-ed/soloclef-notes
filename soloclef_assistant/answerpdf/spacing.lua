-- Space after lists and tables, for pandoc's Word writer (render.go passes
-- it as --lua-filter).
--
-- Word and LibreOffice give a list's end and a table no space of their own:
-- the gap is whatever the paragraphs on either side ask for. A list's items
-- ("Compact") ask for almost none after them, and a paragraph asks for none
-- above it, so a paragraph or a table after a list sat flush against its last
-- item, and text sat flush under a table. A table style cannot say otherwise
-- (it styles only what is inside the table), so a thin empty paragraph in the
-- BlockGap style (reference/word/styles.xml) is put between them.
--
-- A heading or a code block after a list needs none: each asks for its own
-- space above. Nothing is put after the last block of a run, so a nested
-- list ending its item adds no gap inside the outer list.

local gap = pandoc.RawBlock('openxml',
  '<w:p><w:pPr><w:pStyle w:val="BlockGap"/></w:pPr></w:p>')

local function is_list(block)
  return block.t == 'BulletList' or block.t == 'OrderedList'
end

-- needs_gap says whether `block`, followed by `next`, needs the gap between.
local function needs_gap(block, next)
  if next == nil then
    return false
  end
  if block.t == 'Table' then
    return true
  end
  return is_list(block) and next.t ~= 'Header' and next.t ~= 'CodeBlock'
    and not is_list(next)
end

-- Every run of blocks: the document, and inside lists, quotes and cells.
function Blocks(blocks)
  local out = {}
  for i, block in ipairs(blocks) do
    out[#out + 1] = block
    if needs_gap(block, blocks[i + 1]) then
      out[#out + 1] = gap
    end
  end
  return out
end
