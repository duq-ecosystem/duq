## MODIFIED Requirements

### Requirement: The model is told what there is to search
The description of `tool_search` SHALL list every connected server: `<group>: <names>` when its tools are held, and `<group>: not read yet, a search reads it` when not; when those lines exceed `DUQ_TOOLS_LISTING_LIMIT` bytes, held groups SHALL show `<n> tools` (`1 tool` for one) instead. When a `tools.Group` carries a non-empty `Note`, its line SHALL end with ` [<note>]` in both full and count forms.

#### Scenario: Pipeline: The description lists the servers with their tools
- **GIVEN** held groups `a` (`a_x`, `a_y`) and `b` (`b_z`), and a listing limit of 4096
- **WHEN** the tools are listed
- **THEN** the description of `tool_search` ends with the lines `a: a_x, a_y` and `b: b_z`

#### Scenario: Pipeline: An unread server is named without asking it
- **GIVEN** an unread group `a` and a held group `b` (`b_z`)
- **WHEN** the tools are listed
- **THEN** the description of `tool_search` has `a: not read yet, a search reads it` and `b: b_z`, and `a` is not read

#### Scenario: Pipeline: A long list becomes the numbers of tools
- **GIVEN** the same held groups and a listing limit of 10
- **WHEN** the tools are listed
- **THEN** the description of `tool_search` ends with the lines `a: 2 tools` and `b: 1 tool`

#### Scenario: Pipeline: Group notes appear on unread, full, and collapsed server lines
- **GIVEN** an unread group `gmail` with `Note` `"accounts: a@example.com (default), b@example.com"`, a held group `cal` with two tools and the same `Note`, and a held group `plain` without `Note`
- **WHEN** the tools are listed with listing limits `4096` and `10`
- **THEN** `gmail` ends with ` [accounts: a@example.com (default), b@example.com]` without being read, `cal` shows tool names followed by ` [accounts: ...]` at `4096` and `2 tools [accounts: ...]` at `10`, and `plain` shows no brackets
