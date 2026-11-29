const PolyList = ({ polys, activePolyId, setActivePolyId, activePoint, setActivePoint, getUser, remove, editing, setEditing, selected, setSelected }) => {
    const listOpenKey = "list-open";
    const listOpenInit = localStorage.getItem(listOpenKey);
    const [listOpen, setListOpen] = React.useState((listOpenInit === null || listOpenInit === 'true'));
    const [lastSelected, setLastSelected] = React.useState(null);

    React.useEffect(() => {
        if (selected.length === 0) {
            setLastSelected(null);
        }
    }, [selected, activePolyId]);

    if (polys === undefined) {
        return
    }

    function isActivePoly(polyId) {
        return (activePolyId === polyId);
    }

    function isActivePoint(point) {
        return (activePoint !== undefined && activePoint.x === point.x && activePoint.y === point.y);
    }

    function listliClick(polyId) {
        if (isActivePoly(polyId)) {
            setActivePolyId("");
            return
        }

        setActivePolyId(polyId);
    }

    function toggleSelect(polyId, index, shiftKey) {
        const anchor = lastSelected !== null ? lastSelected : (editing && editing.polyId === polyId ? editing.index : null);
        if (editing) {
            setEditing(null);
        }
        setSelected(prev => {
            const next = new Set(prev);
            const add = !next.has(index);
            if (shiftKey && anchor !== null) {
                const start = Math.min(anchor, index);
                const end = Math.max(anchor, index);
                for (let idx = start; idx <= end; idx++) {
                    if (add) {
                        next.add(idx);
                    } else {
                        next.delete(idx);
                    }
                }
            } else if (add) {
                next.add(index);
            } else {
                next.delete(index);
            }
            return Array.from(next);
        });
        setLastSelected(index);
    }

    let newest;
    if (polys.length > 0) {
        newest = polys.reduce((a, b) => { return Number(a.id) > Number(b.id) ? a : b });
    }

    let items = polys.filter(poly => {
        return poly.points.length > 1 || (poly.kind === "marker" && poly.points.length > 0) || poly.id === newest.id;
    }).toSorted((a, b) => {
        const an = Number(a.id);
        const bn = Number(b.id);

        // Reversed
        if (an > bn) return -1;
        if (bn > an) return 1;
        return 0;
    }).map(poly => {
        let showPoints = (activePolyId === poly.id);
        let points;

        // Get list of points, if active for this poly
        if (showPoints) {
            const selectedSet = new Set(selected.filter(i => i >= 0 && i < poly.points.length));

            points = poly.points.map((point, i) => {
                const isEditing = editing && editing.polyId === poly.id && editing.index === i;
                const isSelected = selectedSet.has(i);
                const pointClass = "pointitem" + (isActivePoint(point) ? " activepoint" : "") + (isEditing ? " editingpoint" : "") + (isSelected ? " selectedpoint" : "");
                const pointStyle = {
                    "backgroundColor": `color-mix(in srgb, ${biomeColor(point.biome)} 15%, white)`,
                };

                let label = (point.label !== undefined) ? <div>{point.label.toLowerCase()}</div> : null;
                return (
                    <li
                        style={pointStyle}
                        className={pointClass}
                        key={i}
                        onMouseDown={(e) => { if (e.shiftKey) e.preventDefault(); }}
                        onClick={(e) => {
                            setActivePoint(point);
                            if (e.shiftKey) {
                                toggleSelect(poly.id, i, true);
                            } else {
                                setLastSelected(i);
                            }
                        }}
                    >
                        <input
                            type="checkbox"
                            className="pointcheck"
                            checked={isSelected}
                            onClick={(e) => { e.stopPropagation(); toggleSelect(poly.id, i, e.shiftKey); }}
                            onChange={() => {}}
                        />
                        <div className={"pointxy"}>({point.x}, {point.y})</div>
                        <div className={"pointlabel"}>{label}</div>
                        <div className={"pointactions"}>
                            <div className={"pointedit"} onClick={(e) => { e.stopPropagation(); setActivePoint(point); setSelected([]); setEditing({ polyId: poly.id, index: i, point: point }); }}>edit</div>
                            <div className={"pointdel"} onClick={(e) => { e.stopPropagation(); remove(poly.id, i); }}>delete</div>
                        </div>
                    </li>
                )
            })
        }

        const users = getUser(poly.userId);

        // Return poly
        return (
            <li key={poly.id}>
                <div className={"polyitem" + (isActivePoly(poly.id) ? " activepolyitem" : "")} onClick={() => { listliClick(poly.id) }}>
                    <div className={"polysize"}>{poly.points.length}</div>
                    <div>{users && users.length > 0 && users[0].name}</div>
                    <div className={"polykind"}>{poly.kind}</div>
                </div>
                {showPoints && <ul className={"pointset"}>{points}</ul>}
            </li>
        );
    });

    return (
        <div id="listcontainer">
            <div id="listshrink" onClick={() => { localStorage.setItem(listOpenKey, !listOpen); setListOpen(!listOpen); }}>
                <img id="shrinkarrow" className={listOpen ? "flipY" : ""} src="/images/down-arrow.png" height="8px"></img>
            </div>
            <ul id="list" className={"thinscroll" + (listOpen ? " list-open" : " list-closed")}>
                {items}
            </ul>
        </div>
    )
}
