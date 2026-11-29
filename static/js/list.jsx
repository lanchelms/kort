const PolyList = ({ polys, activePolyId, setActivePolyId, activePoint, setActivePoint, getUser, remove, editing, setEditing }) => {
    const listOpenKey = "list-open";
    const listOpenInit = localStorage.getItem(listOpenKey);
    const [listOpen, setListOpen] = React.useState((listOpenInit === null || listOpenInit === 'true'));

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
            points = poly.points.map((point, i) => {
                const isEditing = editing && editing.polyId === poly.id && editing.index === i;
                const pointClass = "pointitem" + (isActivePoint(point) ? " activepoint" : "") + (isEditing ? " editingpoint" : "");
                const pointStyle = {
                    "backgroundColor": `color-mix(in srgb, ${biomeColor(point.biome)} 15%, white)`,
                };

                let label = (point.label !== undefined) ? <div>{point.label.toLowerCase()}</div> : null;
                return (
                    <li style={pointStyle} className={pointClass} key={i} onClick={() => setActivePoint(point)}>
                        <div className={"pointxy"}>({point.x}, {point.y})</div>
                        <div className={"pointlabel"}>{label}</div>
                        <div className={"pointactions"}>
                            <div className={"pointedit"} onClick={(e) => { e.stopPropagation(); setActivePoint(point); setEditing({ polyId: poly.id, index: i, point: point }); }}>edit</div>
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
