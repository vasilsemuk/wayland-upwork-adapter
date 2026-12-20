do
-- Runtime-only, application-specific preference. No config reload or global
-- layout change: preserve Upwork's own requested sizes for newly opened windows.
if not _G.wayup_upwork_floating_rule then
    _G.wayup_upwork_floating_rule = hl.window_rule({
        name = "wayup-upwork-floating",
        match = { class = "^(Upwork|upwork)$" },
        float = true,
    })
end
end
