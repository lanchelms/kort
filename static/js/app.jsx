
const App = () => {
    const [polys, setPolys] = React.useState();
    const [activePolyId, setActivePolyId] = React.useState("");
    const [activePoint, setActivePoint] = React.useState();
    const [pingPoints, setPingPoints] = React.useState([]);
    const [otherPingPoints, setOtherPingPoints] = React.useState([]);
    const [discordOutcome] = React.useState(new URLSearchParams(window.location.search).get("discord"));
    const [bearer, setBearer] = React.useState(() =>
        discordOutcome === "ok" ? null : localStorage.getItem("token"));
    const [session, setSession] = React.useState(null);
    const [authError, setAuthError] = React.useState("");
    const userId = session && session.user ? session.user.id : null;
    const signedIn = Boolean(userId);
    const [isLoading, setIsLoading] = React.useState(true);
    const [users, setUsers] = React.useState();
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
        if (editing || selected.length > 0) {
            cancelDrawing();
        }
    }, [editing, selected]);

    React.useEffect(() => {
        if (!discordOutcome) return;
        if (discordOutcome === "denied") setAuthError("Your Discord account needs an eligible role in the configured server.");
        if (discordOutcome === "failed") setAuthError("Discord sign-in failed. Please try again.");
        window.history.replaceState(null, "", "/");
    }, []);

    React.useEffect(() => {
        let active = true;
        fetch("/auth/session", { headers }).then(res => {
            if (!res.ok) throw new Error("Could not check sign-in");
            return res.json();
        }).then(status => {
            if (!active) return;
            if (discordOutcome === "ok" && !bearer) {
                if (status.user && status.user.id.startsWith("discord:")) {
                    localStorage.removeItem("token");
                } else {
                    const saved = localStorage.getItem("token");
                    if (saved) setBearer(saved);
                }
            }
            setSession(status);
            if (bearer && !status.user) {
                localStorage.removeItem("token");
                setBearer(null);
                setAuthError("Local token is invalid.");
            }
        }).catch(err => {
            if (active) setAuthError(err.message);
        });
        return () => { active = false; };
    }, [bearer]);

    async function authenticatedFetch(path, options) {
        const response = await fetch(path, options);
        if (response.status === 401) {
            // Some existing permission denials also return 401.
            const check = await fetch("/auth/session", { headers });
            if (check.ok && !(await check.json()).user) {
                localStorage.removeItem("token");
                setBearer(null);
                setSession(current => current ? { ...current, user: null } : null);
                setAuthError("Session expired. Sign in again.");
            }
        }
        return response;
    }

    async function logout() {
        if (session && session.discord) {
            try {
                const response = await fetch("/auth/logout", { method: "POST" });
                if (!response.ok) throw new Error("Could not sign out");
            } catch (_err) {
                setAuthError("Could not sign out. Please try again.");
                return;
            }
        }
        localStorage.removeItem("token");
        setBearer(null);
        setSession(current => current ? { ...current, user: null } : null);
        setAuthError("");
    }

    React.useEffect(() => {
        if (signedIn) return;
        setEditing(null);
        setSelected([]);
        setUsers(undefined);
        cancelDrawing();
    }, [signedIn]);

    React.useEffect(() => {
        if (!signedIn) return;
        const stream = new EventSource("/events?stream=points");
        const timers = new Set();
        stream.addEventListener("ping", e => {
            const message = JSON.parse(e.data);
            setOtherPingPoints(prev => [...prev.slice(-20), message]);
            const timer = setTimeout(() => {
                timers.delete(timer);
                setOtherPingPoints(prev => prev.filter(point =>
                    point.point.x !== message.point.x || point.point.y !== message.point.y));
            }, 300000);
            timers.add(timer);
        });
        return () => {
            stream.close();
            timers.forEach(timer => clearTimeout(timer));
            setOtherPingPoints([]);
        };
    }, [signedIn]);

    function handleLoginSubmit(e) {
        e.preventDefault();

        const data = new FormData(e.target);
        const token = data.get("token");

        if (token) {
            setAuthError("");
            setSession(current => current ? { ...current, user: null } : null);
            localStorage.setItem("token", token.trim());
            setBearer(token.trim());
        }
    }

    React.useEffect(() => {
        if (!signedIn) return;

        let active = true;
        authenticatedFetch("/users", { headers }).then(res => {
            if (!res.ok) throw new Error("Could not load users");
            return res.json();
        }).then(json => {
            if (active) setUsers(json);
        }).catch(err => {
            if (active) setAuthError(err.message);
        });
        return () => { active = false; };
    }, [userId]);

    React.useEffect(() => {
        fetch("/polys").then(res => {
            if (!res.ok) {
                throw new Error(res.statusText, res.body);
            }

            return res.json();
        }).then(json => {
            setPolys(json);

            if (json.length > 0) {
                let newest = json.reduce((a, b) => { return Number(a.id) > Number(b.id) ? a : b });
                setActivePolyId(newest.id);
            }

            setTimeout(function () {
                setIsLoading(false);
            }, 150);
        });
    }, []);

    function append(point) {
        return authenticatedFetch(`/points/${activePolyId}`, { body: JSON.stringify([point]), method: "PUT", headers: headers })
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

        return authenticatedFetch("/poly", { body: JSON.stringify(update), method: "POST", headers: headers }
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
        return authenticatedFetch(`/point/${polyId}/${index}`, { body: JSON.stringify(point), method: "PUT", headers: headers })
            .then(res => {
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
        return authenticatedFetch(`/points/${polyId}/biome`, {
            body: JSON.stringify({ offsets: offsets, biome: biome }),
            method: "PATCH",
            headers: headers,
        }).then(res => {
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
        return authenticatedFetch(`/point/${p}/${i}`, { method: "DELETE", headers: headers })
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
                setPolys(prev => {
                    let active = prev.find(poly => poly.id === p);
                    if (active) {
                        active.points.splice(i, 1);
                    }
                    return [...prev];
                });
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
        if (signedIn) {
            setActivePolyId(polyId);
        }
    }

    function handleEditPoint(polyId, index, point) {
        if (!signedIn) return;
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
        headers,
        authenticatedFetch,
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
                onEditPoint={signedIn ? handleEditPoint : undefined}
                drawKind={drawKind}
                drawPoints={drawPoints}
                drawBiome={drawBiome}
                drawLabel={drawLabel}
                onAddDrawPoint={addDrawPoint}
                onFinishDraw={finishDrawing}
            />
            {signedIn && <img id="logout" src="images/xmark.svg" onClick={logout} />}
            <Compass />
            {signedIn && <Ping {...pingProps} />}
            {signedIn && <Sidebar {...sidebarProps}>
                <PolyList polys={polys} {...polyListProps} />
            </Sidebar>}
            {!signedIn &&
                <div id="login">
                    <form id="loginform" onSubmit={handleLoginSubmit}>
                        <label htmlFor="token">Token</label>
                        <input id="token" name="token" type="text" autoComplete="off" />
                        <input type="submit" value="Login" />
                    </form>
                    {session && session.discord && <a href="/auth/discord/login">Sign in with Discord</a>}
                </div>}
            {authError && <p id="auth-error" role="alert">{authError}</p>}
            {isLoading && <div id="loading"><span className="loader"></span></div>}
        </div>
    )
}
