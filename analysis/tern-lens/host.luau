--!nonstrict
-- Lens for the thesis analysis scripts (analysis/*.py, analysis/run_all.sh).
--
-- The scripts print tables as lines `column | column | column`, the first line of a table being its header.
-- A line `=== name` starts a section (run_all.sh) and any other line is a note.
-- This lens turns consecutive `a | b | c` lines into a native table; the raw output stays one click away.
--
-- A native table hides its right-most columns when the pane is narrow and cannot scroll sideways.
-- Two things keep every value reachable:
--   * the badge "Text" switches to aligned monospaced text that scrolls sideways;
--   * every row's tooltip shows the whole row.

local ui = tern.ui

local function trim(s)
	return string.match(s, "^%s*(.-)%s*$")
end

local function split_cells(line)
	local cells = {}
	for _, part in string.split(line, " | ") do
		table.insert(cells, trim(part))
	end
	return cells
end

local function is_numeric(cell)
	return string.match(cell, "^%-?%d[%d,%.%%/ ]*$") ~= nil
end

local function is_ratio(cell)
	return string.match(cell, "^[%d:]+$") ~= nil and string.find(cell, ":", 1, true) ~= nil
end

local function mode_badge(label, active, value)
	local node = ui.badge(label, if active then "accent" else "muted")
	local p = node.p or {}
	p.actions = { click = "mode=" .. value }
	node.p = p
	return node
end

-- One table as aligned monospaced text (numbers right-aligned), for the sideways-scrolling view.
local function as_text(b)
	local n = #b.header
	local width, numeric = {}, {}
	for i = 1, n do
		width[i] = #b.header[i]
		numeric[i] = true
		for _, row in b.rows do
			local cell = row[i] or ""
			width[i] = math.max(width[i], #cell)
			if not is_numeric(cell) then
				numeric[i] = false
			end
		end
	end
	local function line(cells, header)
		local parts = {}
		for i = 1, n do
			local cell = cells[i] or ""
			local pad = string.rep(" ", width[i] - #cell)
			if numeric[i] and not header then
				parts[i] = pad .. cell
			else
				parts[i] = cell .. pad
			end
		end
		return table.concat(parts, "  ")
	end
	local out = { line(b.header, true) }
	local rule = {}
	for i = 1, n do
		rule[i] = string.rep("-", width[i])
	end
	table.insert(out, table.concat(rule, "  "))
	for _, row in b.rows do
		table.insert(out, line(row, false))
	end
	return table.concat(out, "\n")
end

local function as_table(b)
	local cols = {}
	for i = 1, #b.header do
		local all_num, all_ratio = true, true
		for _, row in b.rows do
			local cell = row[i] or ""
			if not is_numeric(cell) then
				all_num = false
			end
			if not is_ratio(cell) then
				all_ratio = false
			end
		end
		table.insert(cols, {
			id = "c" .. i,
			head = b.header[i],
			align = if all_num then "end" else "start",
			mono = all_ratio,
		})
	end
	local rows = {}
	for r, row in b.rows do
		local cells = {}
		for i = 1, #b.header do
			local cell = row[i] or ""
			local value = tonumber((string.gsub(cell, "%%", "")))
			-- V columns above 10% do not meet the SLO
			if value ~= nil and value > 10 and string.match(b.header[i], "^V[ %(]") ~= nil then
				cells[i] = { ui.span(cell, "warning") }
			else
				cells[i] = cell
			end
		end
		rows[r] = { id = "r" .. r, cells = cells, title = table.concat(row, " | ") }
	end
	return ui.table(cols, rows)
end

local lens: any = {
	open = function(_run, _cx)
		return { blocks = {}, current = nil, mode = "table" }
	end,

	line = function(state, l)
		local text = l.text
		if text == nil or trim(text) == "" then
			state.current = nil
			return
		end
		if string.sub(text, 1, 4) == "=== " then
			state.current = nil
			table.insert(state.blocks, { kind = "title", text = string.sub(text, 5) })
		elseif string.find(text, " | ", 1, true) then
			local cells = split_cells(text)
			local current = state.current
			if current ~= nil and #cells == #current.header then
				table.insert(current.rows, cells)
			else
				current = { kind = "table", header = cells, rows = {} }
				table.insert(state.blocks, current)
				state.current = current
			end
		else
			state.current = nil
			table.insert(state.blocks, { kind = "note", text = text })
		end
	end,

	finish = function(_state, _status) end,

	view = function(state)
		local has_table = false
		for _, b in state.blocks do
			if b.kind == "table" and #b.rows > 0 then
				has_table = true
			end
		end
		if not has_table then
			return nil -- no table in the output: keep the raw output
		end

		local nodes = {
			ui.row({
				mode_badge("Table", state.mode == "table", "table"),
				mode_badge("Text (scrolls sideways)", state.mode == "text", "text"),
			}),
		}
		for _, b in state.blocks do
			if b.kind == "title" then
				table.insert(nodes, ui.text({ ui.span(b.text, "strong") }))
			elseif b.kind == "note" then
				table.insert(nodes, ui.text({ ui.span(b.text, "muted") }))
			elseif #b.rows > 0 then
				if state.mode == "text" then
					table.insert(nodes, ui.node("code", { text = as_text(b) }))
				else
					table.insert(nodes, as_table(b))
				end
			end
		end
		return ui.col(nodes)
	end,

	event = function(state, ev, _cx)
		if ev.ev == "action" and ev.act == "mode" then
			state.mode = if ev.value == "text" then "text" else "table"
		end
	end,
}

tern.lens.define("tables", lens)
