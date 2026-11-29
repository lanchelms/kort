const MIXED_BIOME = "__mixed__";
const biomeOptions = [
    ["", "None"],
    ["meadows", "Meadows"],
    ["forest", "Black Forest"],
    ["swamp", "Swamp"],
    ["mountain", "Mountain"],
    ["ocean", "Ocean"],
    ["plains", "Plains"],
    ["mistlands", "Mistlands"],
    ["north", "Deep North"],
    ["ashlands", "Ashlands"],
];

const Sidebar = ({
    children,
    create,
    append,
    update,
    updateBiome,
    polys,
    activePolyId,
    setActivePoint,
    editing,
    setEditing,
    selected,
    setSelected,
    drawKind,
    drawPoints,
    drawBiome,
    setDrawBiome,
    drawLabel,
    setDrawLabel,
    drawError,
    drawSaving,
    canFinishDraw,
    startDrawing,
    undoDrawPoint,
    finishDrawing,
    cancelDrawing,
}) => {
    const sidebarOpenKey = "sidebar-open";
    const sidebarInit = localStorage.getItem(sidebarOpenKey);
    const [sidebarOpen, setSidebarOpen] = React.useState((sidebarInit === null || sidebarInit === 'true'));
    const [ptX, setPtX] = React.useState("");
    const [ptY, setPtY] = React.useState("");
    const [ptLabel, setPtLabel] = React.useState("");
    const [ptBiome, setPtBiome] = React.useState("ocean");
    const [bulkBiomeDirty, setBulkBiomeDirty] = React.useState(false);
    const [editError, setEditError] = React.useState("");

    const activePoly = polys ? polys.find(poly => poly.id === activePolyId) : null;
    const pointCount = activePoly ? activePoly.points.length : 0;
    const validSelected = selected.filter(i => i >= 0 && i < pointCount);
    const isBulk = !editing && validSelected.length > 0;
    const allSelected = pointCount > 0 && validSelected.length === pointCount;

    React.useEffect(() => {
        setEditError("");
        if (editing) {
            setBulkBiomeDirty(false);
            setSidebarOpen(true);
            setPtX(String(editing.point.x));
            setPtY(String(editing.point.y));
            setPtLabel(editing.point.label || "");
            setPtBiome(editing.point.biome || "");
        } else {
            setPtX("");
            setPtY("");
            setPtLabel("");
            if (validSelected.length === 0) {
                setPtBiome("ocean");
            }
        }
    }, [editing]);

    React.useEffect(() => {
        setEditError("");
        if (editing) return;

        if (validSelected.length === 0) {
            setBulkBiomeDirty(false);
            setPtBiome("ocean");
            return;
        }

        if (!bulkBiomeDirty && activePoly) {
            const biomes = new Set(validSelected.map(i => activePoly.points[i].biome || ""));
            setPtBiome(biomes.size === 1 ? Array.from(biomes)[0] : MIXED_BIOME);
        }
    }, [selected, activePolyId]);

    const drawLabelRef = React.useRef();
    React.useEffect(() => {
        if (drawKind === "marker" && drawLabelRef.current) {
            drawLabelRef.current.focus();
        }
    }, [drawKind, drawPoints]);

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

        if (isBulk) {
            if (ptBiome === MIXED_BIOME) return;
            setEditError("");
            updateBiome(activePolyId, validSelected, ptBiome)
                .then(() => { setSelected([]); })
                .catch(err => { setEditError(err.message || "Update failed"); });
            return;
        }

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

    function handleSidebarKeyDown(e) {
        if (e.key !== "Escape") return;
        if (editing) {
            setEditing(null);
        } else if (isBulk) {
            setSelected([]);
        }
    }

    const isMarker = drawKind === "marker";
    const drawHint = isMarker
        ? (drawPoints.length > 0 ? `Marker (${drawPoints[0].x}, ${drawPoints[0].y})` : "Place marker")
        : `Draw ${drawKind} (${drawPoints.length} ${drawPoints.length === 1 ? "pt" : "pts"})`;
    const drawSubHint = isMarker
        ? "Click map · Enter saves · Esc cancels"
        : (drawKind === "track"
            ? "Click map · Enter finishes · Esc cancels"
            : "Click map · 1st dot / Enter closes · Esc cancels");

    return (
        <div id="sidebar" className={sidebarOpen ? "sidebar-open" : "sidebar-closed"} onKeyDown={handleSidebarKeyDown}>
            <div id="sidebarshrink" onClick={() => { localStorage.setItem(sidebarOpenKey, !sidebarOpen); setSidebarOpen(!sidebarOpen) }}>{sidebarOpen ? "«" : "»"}</div>
            <div id="search">
                <form id="searchform" onSubmit={handleSearchSubmit}>
                    <input type="text" id="searchbox" name="searchbox" placeholder="Search" autoComplete="off" />
                </form>
            </div>
            <div id="newpoint">
                {drawKind ? (
                    <div id="pointform" className="drawing">
                        <div className="drawhint">{drawHint}</div>
                        <div className="drawsubhint">{drawSubHint}</div>
                        {isMarker && (
                            <div>
                                <label htmlFor="drawlabel">Label</label>
                                <input
                                    ref={drawLabelRef}
                                    id="drawlabel"
                                    className="drawlabel"
                                    type="text"
                                    autoComplete="off"
                                    required
                                    value={drawLabel}
                                    onChange={(e) => setDrawLabel(e.target.value)}
                                />
                            </div>
                        )}
                        <div>
                            <label htmlFor="drawbiome">Biome</label>
                            <select id="drawbiome" className="drawbiome" value={drawBiome} onChange={(e) => setDrawBiome(e.target.value)}>
                                {biomeOptions.map(opt => (
                                    <option key={opt[0]} value={opt[0]}>{opt[1]}</option>
                                ))}
                            </select>
                        </div>
                        <div id="buttonrow" className="drawbuttons">
                            {!isMarker && <button type="button" className="draw-action-btn" disabled={drawPoints.length === 0 || drawSaving} onClick={undoDrawPoint}>Undo</button>}
                            <button type="button" className="draw-action-btn" disabled={!canFinishDraw} onClick={finishDrawing}>{drawSaving ? "..." : (isMarker ? "Save" : "Finish")}</button>
                            <button type="button" className="draw-action-btn" disabled={drawSaving} onClick={cancelDrawing}>Cancel</button>
                        </div>
                        {drawError && <div className="formerror">{drawError}</div>}
                    </div>
                ) : (
                    <form id="pointform" className={editing || isBulk ? "editing" : ""} onSubmit={handleFormSubmit}>
                        {isBulk ? (
                            <div id="bulkrow">
                                <span>{validSelected.length} / {pointCount} {pointCount === 1 ? "point" : "points"}</span>
                                <button
                                    type="button"
                                    className="bulkall-btn"
                                    disabled={allSelected}
                                    onClick={() => setSelected(Array.from({ length: pointCount }, (_, i) => i))}
                                >All</button>
                            </div>
                        ) : [
                            <div key="pointrow" id="pointrow">
                                <div><label htmlFor="x">x</label><input id="x" name="x" type="number" min="-10000" max="10000" required value={ptX} onChange={(e) => setPtX(e.target.value)} /></div>
                                <div><label htmlFor="y">y</label><input id="y" name="y" type="number" min="-10000" max="10000" required value={ptY} onChange={(e) => setPtY(e.target.value)} /></div>
                            </div>,
                            <div key="labelrow"><label htmlFor="label">Label</label><input type="text" id="label" name="label" autoComplete="off" value={ptLabel} onChange={(e) => setPtLabel(e.target.value)} /></div>,
                        ]}
                        <div>
                            <label htmlFor="biome">Biome</label>
                            <select id="biome" name="biome" value={ptBiome} onChange={(e) => { setPtBiome(e.target.value); if (isBulk) setBulkBiomeDirty(true); }}>
                                {isBulk && ptBiome === MIXED_BIOME && <option value={MIXED_BIOME} disabled>Mixed</option>}
                                {biomeOptions.map(opt => (
                                    <option key={opt[0]} value={opt[0]}>{opt[1]}</option>
                                ))}
                            </select>
                        </div>
                        <div id="buttonrow">
                            {editing || isBulk ? [
                                <input key="save" type="submit" value="Save" name="save" className="append-btn" disabled={isBulk && ptBiome === MIXED_BIOME} />,
                                <button key="cancel" type="button" className="cancel-btn" onClick={() => { if (editing) { setEditing(null); } else { setSelected([]); } }}>Cancel</button>,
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
                                <div key="draw" className="dropdown draw-dropdown">
                                    <button type="button" className="dropbtn" title="Draw or place on map" onClick={(e) => { e.preventDefault(); e.currentTarget.focus(); }}>Draw</button>
                                    <ul className="dropdown-menu">
                                        <li onClick={() => { startDrawing("marker", ptBiome, ptLabel); setPtLabel(""); }}>Marker</li>
                                        <li onClick={() => startDrawing("track", ptBiome)}>Track</li>
                                        <li onClick={() => startDrawing("outline", ptBiome)}>Outline</li>
                                    </ul>
                                </div>,
                            ]}
                        </div>
                        {editError && <div className="formerror">{editError}</div>}
                    </form>
                )}
            </div>
            {children}
        </div>
    )
}
