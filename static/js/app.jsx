
const App = () => {
    const [polys, setPolys] = React.useState();
    const [activePolyId, setActivePolyId] = React.useState("");
    const [activePoint, setActivePoint] = React.useState();
    const [pingPoints, setPingPoints] = React.useState([]);
    const [otherPingPoints, setOtherPingPoints] = React.useState([]);
    const [bearer, setBearer] = React.useState(localStorage.getItem("token"));
    const [isLoading, setIsLoading] = React.useState(true);
    const [users, setUsers] = React.useState();
    const [userId, setUserId] = React.useState();
    const [pointStream, setPointStream] = React.useState();
    const [editing, setEditing] = React.useState(null);
    const [selected, setSelected] = React.useState([]);
    const [drawKind, setDrawKind] = React.useState("");
    const [drawPoints, setDrawPoints] = React.useState([]);
    const [drawBiome, setDrawBiome] = React.useState("");
    const [drawLabel, setDrawLabel] = React.useState("");
    const [drawError, setDrawError] = React.useState("");
    const [drawSaving, setDrawSaving] = React.useState(false);

    const headers = { "Content-Type": "application/json" }
    if (bearer) {
        headers["Authorization"] = `Bearer ${bearer}`;
    }

    function cancelDrawing() {
        setDrawKind("");
        setDrawPoints([]);
        setDrawLabel("");
        setDrawError("");
        setDrawSaving(false);
    }

    React.useEffect(() => {
        setEditing(prev => (prev && prev.polyId === activePolyId) ? prev : null);
        setSelected([]);
    }, [activePolyId]);

    React.useEffect(() => {
        if (activePolyId && polys && !polys.some(poly => poly.id === activePolyId)) {
            setActivePolyId("");
        }
    }, [polys, activePolyId]);

    React.useEffect(() => {
        if (editing || selected.length > 0) {
            cancelDrawing();
        }
    }, [editing, selected]);

    React.useEffect(() => {
        if (!bearer) {
            setEditing(null);
            setSelected([]);
            cancelDrawing();
        }
        if (bearer === undefined) return;
        const tokenStorage = localStorage.getItem("token");
        if (tokenStorage == null) return;

        let token;
        try {
            token = JSON.parse(atob(tokenStorage.trim()));
        } catch (_err) {
            console.log("removing bad token");
            localStorage.removeItem("token");
            return;
        }


        setUserId(token.i);
    }, [bearer]);

    React.useEffect(() => {
        if (!bearer) return;

        if (pointStream === undefined) {
            const stream = new EventSource("/events?stream=points");

            // Ping handler
            stream.addEventListener("ping", (e) => {
                const m = JSON.parse(e.data);

                // Add new point. Keep a max of 20 previous.
                setOtherPingPoints(prev => {
                    return [...prev.slice(-20), m];
                });

                // Clear the point after 90 seconds.
                setTimeout(() => {
                    setOtherPingPoints(prev => {
                        return [...prev.filter((pt) => {
                            return !(pt.point.x === m.point.x && pt.point.y === m.point.y);
                        })];
                    });
                }, 300000);
            });

            setPointStream(stream);
            return
        }
    }, [pointStream, bearer]);


    function handleLoginSubmit(e) {
        e.preventDefault();

        const data = new FormData(e.target);
        const token = data.get("token");

        if (token) {
            localStorage.setItem("token", token.trim());
            setBearer(token.trim());
        }
    }

    React.useEffect(() => {
        if (!bearer) return;

        fetch("/users", { headers: headers }).then(res => {
            if (!res.ok) {
                throw new Error(res.statusText, res.body);
            }

            return res.json();
        }).then(json => {
            setUsers(json);
        });
    }, [bearer]);

    React.useEffect(() => {
        fetch("/polys", { headers: headers }).then(res => {
            if (!res.ok) {
                throw new Error(res.statusText, res.body);
            }

            return res.json();
        }).then(json => {
            const nonEmpty = (json || []).filter(poly => poly.points && poly.points.length > 0);
            setPolys(nonEmpty);

            if (nonEmpty.length > 0) {
                let newest = nonEmpty.reduce((a, b) => { return Number(a.id) > Number(b.id) ? a : b });
                setActivePolyId(newest.id);
            } else {
                setActivePolyId("");
            }

            setTimeout(function () {
                setIsLoading(false);
            }, 150);
        });
    }, [bearer]);

    function append(point) {
        return fetch(`/points/${activePolyId}`, { body: JSON.stringify([point]), method: "PUT", headers: headers })
            .then(res => {
                if (!res.ok) {
                    throw new Error(res.statusText, res.body);
                }

                setPolys(prev => {
                    let active = prev.find(poly => poly.id === activePolyId)
                    active.points.push(point);
                    return [...prev];
                });
            });
    }

    function create(point, kind) {
        let update = {
            kind: kind,
            points: Array.isArray(point) ? point : [point],
        };

        return fetch("/poly", { body: JSON.stringify(update), method: "POST", headers: headers }
        ).then(res => {
            if (!res.ok) {
                throw new Error(res.statusText, res.body);
            }

            return res.json();
        }).then(json => {
            update.id = json.id;
            update.userId = userId;
            setPolys(prev => [...(prev || []), update]);
            setActivePolyId(json.id);
        });
    }

    function update(polyId, index, point) {
        return fetch(`/point/${polyId}/${index}`, { body: JSON.stringify(point), method: "PUT", headers: headers })
            .then(res => {
                if (res.status === 401) {
                    localStorage.removeItem("token");
                    setBearer();
                    throw new Error("Session invalid");
                }
                if (res.status === 403) {
                    throw new Error("Not allowed to edit this item");
                }
                if (!res.ok) {
                    throw new Error(res.statusText || "Failed to update point");
                }

                return res.json();
            }).then(saved => {
                setPolys(prev => prev.map(poly => {
                    if (poly.id !== polyId) return poly;
                    const points = [...poly.points];
                    points[index] = saved;
                    return Object.assign({}, poly, { points: points });
                }));
                setActivePoint(saved);
                return saved;
            });
    }

    function updateBiome(polyId, offsets, biome) {
        return fetch(`/points/${polyId}/biome`, {
            body: JSON.stringify({ offsets: offsets, biome: biome }),
            method: "PATCH",
            headers: headers,
        }).then(res => {
            if (res.status === 401) {
                localStorage.removeItem("token");
                setBearer();
                throw new Error("Session invalid");
            }
            if (res.status === 403) {
                throw new Error("Not allowed to edit this item");
            }
            if (!res.ok) {
                throw new Error(res.statusText || "Failed to update biome");
            }

            return res.json();
        }).then(points => {
            setPolys(prev => prev.map(poly => {
                if (poly.id !== polyId) return poly;
                return Object.assign({}, poly, { points: points });
            }));
            if (editing && editing.polyId === polyId && offsets.indexOf(editing.index) !== -1) {
                setEditing(prev => prev ? Object.assign({}, prev, { point: points[prev.index] }) : null);
            }
            return points;
        });
    }

    function remove(p, i) {
        return fetch(`/point/${p}/${i}`, { method: "DELETE", headers: headers })
            .then(res => {
                if (!res.ok) {
                    throw new Error(res.statusText, res.body);
                }

                if (editing && editing.polyId === p) {
                    setEditing(null);
                }
                if (activePolyId === p) {
                    setSelected([]);
                }
                setPolys(prev => (prev || []).reduce((acc, poly) => {
                    if (poly.id !== p) {
                        acc.push(poly);
                        return acc;
                    }
                    const points = poly.points.filter((_, idx) => idx !== i);
                    if (points.length > 0) {
                        acc.push(Object.assign({}, poly, { points: points }));
                    }
                    return acc;
                }, []));
            });
    }

    let userCache = {};
    function getUser(id) {
        if (users === undefined) {
            return
        }
        if (id in userCache) {
            return userCache[id];
        }

        let filtered = users.filter(user => user.id === id);
        userCache[id] = filtered;

        return filtered;
    }

    function handleSelectPoint(polyId, index, point) {
        setActivePoint(Object.assign({}, point, { polyId: polyId, index: index }));
        if (bearer) {
            setActivePolyId(polyId);
        }
    }

    function handleEditPoint(polyId, index, point) {
        if (!bearer) return;
        cancelDrawing();
        setSelected([]);
        setActivePolyId(polyId);
        setActivePoint(Object.assign({}, point, { polyId: polyId, index: index }));
        setEditing({ polyId: polyId, index: index, point: point });
    }

    function startDrawing(kind, biome, label) {
        setEditing(null);
        setSelected([]);
        setDrawError("");
        setDrawPoints([]);
        setDrawBiome(biome || "");
        setDrawLabel(kind === "marker" ? (label || "") : "");
        setDrawSaving(false);
        setDrawKind(kind || "outline");
    }

    function addDrawPoint(x, y) {
        const sx = String(x);
        const sy = String(y);
        setDrawError("");
        if (drawKind === "marker") {
            setDrawPoints([{ x: sx, y: sy }]);
            return;
        }
        setDrawPoints(prev => {
            const last = prev[prev.length - 1];
            if (last && last.x === sx && last.y === sy) return prev;
            return [...prev, { x: sx, y: sy }];
        });
    }

    function undoDrawPoint() {
        setDrawError("");
        setDrawPoints(prev => prev.slice(0, -1));
    }

    const canFinishDraw = !drawSaving && (
        (drawKind === "outline" && drawPoints.length >= 3) ||
        (drawKind === "track" && drawPoints.length >= 2) ||
        (drawKind === "marker" && drawPoints.length >= 1 && drawLabel.trim().length > 0)
    );

    function finishDrawing() {
        if (!canFinishDraw) return;
        setDrawSaving(true);
        setDrawError("");

        let pts;
        if (drawKind === "marker") {
            pts = [{
                x: drawPoints[0].x,
                y: drawPoints[0].y,
                label: drawLabel.trim(),
                biome: drawBiome,
            }];
        } else {
            pts = drawPoints.map(pt => ({
                x: pt.x,
                y: pt.y,
                biome: drawBiome,
            }));
            if (drawKind === "outline") {
                const first = pts[0];
                const last = pts[pts.length - 1];
                if (first.x !== last.x || first.y !== last.y) {
                    pts.push({ x: first.x, y: first.y, biome: drawBiome });
                }
            }
        }

        const kind = drawKind;
        create(pts, kind)
            .then(() => {
                cancelDrawing();
            })
            .catch(err => {
                setDrawSaving(false);
                setDrawError(err.message || ("Failed to save " + kind));
            });
    }

    React.useEffect(() => {
        if (!drawKind) return;

        function onKeyDown(e) {
            if (e.key === "Escape") {
                e.preventDefault();
                cancelDrawing();
                return;
            }

            const tag = e.target && e.target.tagName;
            if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || tag === "BUTTON") {
                if (e.key === "Enter" && tag === "INPUT" && canFinishDraw) {
                    e.preventDefault();
                    finishDrawing();
                }
                return;
            }

            if (e.key === "Backspace" || ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "z")) {
                e.preventDefault();
                undoDrawPoint();
            } else if (e.key === "Enter" && canFinishDraw) {
                e.preventDefault();
                finishDrawing();
            }
        }

        window.addEventListener("keydown", onKeyDown);
        return () => window.removeEventListener("keydown", onKeyDown);
    }, [drawKind, drawPoints, drawBiome, drawLabel, drawSaving]);

    const polyListProps = {
        activePolyId,
        setActivePolyId,
        activePoint,
        setActivePoint,
        getUser,
        remove,
        editing,
        setEditing,
        selected,
        setSelected,
    }

    const sidebarProps = {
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
    }

    const pingProps = {
        setActivePoint,
        setPingPoints,
        pingPoints,
        headers,
    }

    return (
        <div>
            <Cartograph
                polys={polys}
                activePoint={activePoint}
                pingPoints={pingPoints}
                otherPingPoints={otherPingPoints}
                getUser={getUser}
                onSelectPoint={handleSelectPoint}
                onEditPoint={bearer ? handleEditPoint : undefined}
                drawKind={drawKind}
                drawPoints={drawPoints}
                drawBiome={drawBiome}
                drawLabel={drawLabel}
                onAddDrawPoint={addDrawPoint}
                onFinishDraw={finishDrawing}
            />
            <img id="logout" src="images/xmark.svg" onClick={() => { localStorage.removeItem("token"); setPolys(); setBearer(); }} />
            <Compass />
            {bearer && <Ping {...pingProps} />}
            {bearer && <Sidebar {...sidebarProps}>
                <PolyList polys={polys} {...polyListProps} />
            </Sidebar>}
            {!bearer &&
                <div id="login">
                    <form id="loginform" onSubmit={handleLoginSubmit}>
                        <label htmlFor="token">Token</label>
                        <input id="token" name="token" type="text" autoComplete="off" />
                        <input type="submit" value="Login" />
                    </form>
                </div>}
            {isLoading && <div id="loading"><span className="loader"></span></div>}
        </div>
    )
}
