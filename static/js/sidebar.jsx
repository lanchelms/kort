const Sidebar = ({ children, create, append, update, polys, activePolyId, setActivePoint, editing, setEditing }) => {
    const sidebarOpenKey = "sidebar-open";
    const sidebarInit = localStorage.getItem(sidebarOpenKey);
    const [sidebarOpen, setSidebarOpen] = React.useState((sidebarInit === null || sidebarInit === 'true'));
    const [ptX, setPtX] = React.useState("");
    const [ptY, setPtY] = React.useState("");
    const [ptLabel, setPtLabel] = React.useState("");
    const [ptBiome, setPtBiome] = React.useState("ocean");
    const [editError, setEditError] = React.useState("");

    React.useEffect(() => {
        setEditError("");
        if (editing) {
            setPtX(String(editing.point.x));
            setPtY(String(editing.point.y));
            setPtLabel(editing.point.label || "");
            setPtBiome(editing.point.biome || "");
        } else {
            setPtX("");
            setPtY("");
            setPtLabel("");
            setPtBiome("ocean");
        }
    }, [editing]);

    function labelMatch(point, search) {
        return point.label.toLowerCase().includes(search.toLowerCase());
    }

    function canAppend() {
        return activePolyId === undefined || activePolyId === ""
    }

    function handleSearchSubmit(e) {
        e.preventDefault();

        const data = new FormData(e.target);
        const search = data.get("searchbox");

        let matches = polys.filter(poly => {
            return poly.points.some(point => point.label && labelMatch(point, search))
        }).map(poly => {
            return poly.points.filter(point => {
                return point.label && labelMatch(point, search);
            });
        });

        if (matches && matches.length > 0 && matches[0].length > 0) {
            setActivePoint(matches[0][0]);
        }
    }

    function currentPoint() {
        return {
            x: ptX,
            y: ptY,
            label: ptLabel,
            biome: ptBiome,
        };
    }

    function handleFormSubmit(e) {
        e.preventDefault();

        const point = currentPoint();
        if (editing) {
            setEditError("");
            update(editing.polyId, editing.index, point)
                .then(() => { setEditing(null); })
                .catch(err => { setEditError(err.message || "Update failed"); });
            return;
        }

        setActivePoint(point);
        append(point).then(() => { setPtLabel("") });
    }

    function handlePolyCreate(kind) {
        const point = currentPoint();

        setActivePoint(point);
        create(point, kind).then(() => { setPtLabel("") });
    }

    return (
        <div id="sidebar" className={sidebarOpen ? "sidebar-open" : "sidebar-closed"}>
            <div id="sidebarshrink" onClick={() => { localStorage.setItem(sidebarOpenKey, !sidebarOpen); setSidebarOpen(!sidebarOpen) }}>{sidebarOpen ? "«" : "»"}</div>
            <div id="search">
                <form id="searchform" onSubmit={handleSearchSubmit}>
                    <input type="text" id="searchbox" name="searchbox" placeholder="Search" autoComplete="off" />
                </form>
            </div>
            <div id="newpoint">
                <form id="pointform" className={editing ? "editing" : ""} onSubmit={handleFormSubmit} onKeyDown={(e) => { if (editing && e.key === "Escape") setEditing(null); }}>
                    <div id="pointrow">
                        <div><label htmlFor="x">x</label><input id="x" name="x" type="number" min="-10000" max="10000" required value={ptX} onChange={(e) => setPtX(e.target.value)} /></div>
                        <div><label htmlFor="y">y</label><input id="y" name="y" type="number" min="-10000" max="10000" required value={ptY} onChange={(e) => setPtY(e.target.value)} /></div>
                    </div>
                    <div><label htmlFor="label">Label</label><input type="text" id="label" name="label" autoComplete="off" value={ptLabel} onChange={(e) => setPtLabel(e.target.value)} /></div>
                    <div>
                        <label htmlFor="biome">Biome</label>
                        <select id="biome" name="biome" value={ptBiome} onChange={(e) => setPtBiome(e.target.value)}>
                            <option value="">None</option>
                            <option value="meadows">Meadows</option>
                            <option value="forest">Black Forest</option>
                            <option value="swamp">Swamp</option>
                            <option value="mountain">Mountain</option>
                            <option value="ocean">Ocean</option>
                            <option value="plains">Plains</option>
                            <option value="mistlands">Mistlands</option>
                            <option value="north">Deep North</option>
                            <option value="ashlands">Ashlands</option>
                        </select>
                    </div>
                    <div id="buttonrow">
                        {editing ? [
                            <input key="save" type="submit" value="Save" name="save" className="append-btn" />,
                            <button key="cancel" type="button" className="cancel-btn" onClick={() => setEditing(null)}>Cancel</button>,
                        ] : [
                            <input key="append" type="submit" value="Append" name="append" className="append-btn" disabled={canAppend()} />,
                            <div key="new" className="dropdown">
                                <button className="dropbtn" onClick={(e) => e.preventDefault()}>New</button>
                                <ul className="dropdown-menu">
                                    <li onClick={() => handlePolyCreate("marker")}>Marker</li>
                                    <li onClick={() => handlePolyCreate("track")}>Track</li>
                                    <li onClick={() => handlePolyCreate("outline")}>Outline</li>
                                </ul>
                            </div>,
                        ]}
                    </div>
                    {editError && <div className="formerror">{editError}</div>}
                </form>
            </div>
            {children}
        </div>
    )
}
