const Cartograph = ({
    polys,
    activePoint,
    pingPoints,
    otherPingPoints,
    getUser,
    onSelectPoint,
    onEditPoint,
    drawKind,
    drawPoints,
    drawBiome,
    drawLabel,
    onAddDrawPoint,
    onFinishDraw,
}) => {
    const [canvas, setCanvas] = React.useState();
    const [dimensions, setDimensions] = React.useState({
        height: window.innerHeight,
        width: window.innerWidth
    });
    const [otherPingObjects, setOtherPingObjects] = React.useState();
    const [pingObjects, setPingObjects] = React.useState();
    const [polyObjects, setPolyObjects] = React.useState();

    const cRef = React.useRef();
    const labelEntriesRef = React.useRef([]);
    const activePointRef = React.useRef();
    const activePointObjectRef = React.useRef();
    const drawObjectsRef = React.useRef([]);
    const rubberLineRef = React.useRef();
    const skipNextZoomRef = React.useRef(false);
    const dragRef = React.useRef({ down: false, startX: 0, startY: 0, lastX: 0, lastY: 0, moved: false });

    const noFill = "";

    function resized() {
        setDimensions({
            height: window.innerHeight,
            width: window.innerWidth
        });
    };

    React.useEffect(() => {
        window.addEventListener("resize", resized);
        return () => window.removeEventListener("resize", resized);
    }, []);

    React.useEffect(() => {
        if (dimensions === undefined) return;

        const scale = 0.25;
        var canvas = new fabric.StaticCanvas(cRef.current, {
            height: dimensions.height,
            width: dimensions.width,
            viewportTransform: [scale, 0, 0, scale, (dimensions.width / 2), (dimensions.height / 2)],
            renderOnAddRemove: false,
        });
        activePointObjectRef.current = undefined;
        drawObjectsRef.current = [];
        rubberLineRef.current = undefined;
        labelEntriesRef.current = [];
        setCanvas(canvas);

        const circleRadius = 10000;
        let world = new fabric.Circle({
            radius: circleRadius,
            stroke: "slategray",
            left: -circleRadius,
            top: -circleRadius,
            strokeWidth: 2,
            absolutePositioned: true,
        });
        world.set("fill", new fabric.Gradient({
            type: "radial",

            coords: {
                x1: world.width / 2,
                y1: world.height / 2,
                x2: world.width / 2,
                y2: world.height / 2,
                r1: world.width / 50, // inner
                r2: world.width / 2, // outer
            },
            colorStops: [
                { offset: 0, color: "#E5F3FF" },
                { offset: 0.9, color: "aliceblue" },
                { offset: 1, color: "#E5F3FF" },
            ],
        }));
        canvas.add(world);

        // Add a grid, inscribed in the border circle.
        for (var axis = -circleRadius; axis <= circleRadius; axis += circleRadius / 10) {
            let lineParams = {
                stroke: (axis === 0) ? '#aaaaaa' : 'lightgray',
                strokeWidth: (axis === 0) ? 1.3 : 1,
                clipPath: world
            }
            const x = new fabric.Line([-circleRadius, axis, circleRadius, axis], lineParams);
            const y = new fabric.Line([axis, -circleRadius, axis, circleRadius], lineParams);
            canvas.add(x, y);
        }

        // Force a full single render
        canvas.requestRenderAll();
    }, [dimensions, cRef]);

    function bringOverlayToFront(c) {
        if (!c) return;
        if (activePointObjectRef.current) {
            c.bringToFront(activePointObjectRef.current);
        }
        drawObjectsRef.current.forEach((obj) => c.bringToFront(obj));
        if (rubberLineRef.current) {
            c.bringToFront(rubberLineRef.current);
        }
    }

    function applyActiveLabel(c, target) {
        if (!c) return;
        const entries = labelEntriesRef.current;
        let matchedIdx = -1;

        for (let i = 0; i < entries.length; i++) {
            const entry = entries[i];
            let isMatch = false;
            if (target !== undefined && target !== null) {
                if (target.polyId !== undefined && target.index !== undefined) {
                    isMatch = entry.polyId === target.polyId && entry.index === target.index;
                } else {
                    isMatch = String(entry.point.x) === String(target.x) && String(entry.point.y) === String(target.y);
                }
            }

            const stroke = isMatch ? "lightseagreen" : "white";
            if (entry.bg.stroke !== stroke || entry.pc.visible === isMatch) {
                entry.bg.set("stroke", stroke);
                entry.pc.set("visible", !isMatch);
                entry.group.dirty = true;
            }
            if (isMatch) {
                matchedIdx = i;
            }
        }

        if (matchedIdx !== -1) {
            const matched = entries.splice(matchedIdx, 1)[0];
            entries.push(matched);
            c.bringToFront(matched.group);
        }

        bringOverlayToFront(c);
    }

    React.useEffect(() => {
        if (canvas === undefined || polys === undefined) return;

        // Remove all existing objects
        // This fixes double (or worse...) drawing
        // objects as things change.
        if (polyObjects !== undefined) {
            canvas.remove(...polyObjects);
        }

        if (polys.length === 0) {
            labelEntriesRef.current = [];
            setPolyObjects([]);
            canvas.requestRenderAll();
            return;
        }

        // Settings
        const opts = {
            label: {
                radius: 1.7,
                height: 34,
                leftOffset: 8,
                topOffset: -(34 / 2),
            }
        };

        // Create label objects
        const labelEntries = [];
        polys.forEach((poly) => {
            poly.points.forEach((p, idx) => {
                if (p.label === undefined || p.label.length === 0) return;
                const x = Number(p.x);
                const y = -Number(p.y);

                var pc = new fabric.Circle({
                    radius: opts.label.radius,
                    fill: "slategray",
                    visible: true,
                });
                var l = new fabric.Text(p.label, {
                    top: opts.label.topOffset,
                    left: 3 + opts.label.leftOffset,
                    fill: "black",
                    fontFamily: "valheim",
                    fontSize: 20,
                });
                var lp = new fabric.Text(`(${x}, ${-y})`, {
                    top: 20 + opts.label.topOffset,
                    left: 3 + opts.label.leftOffset,
                    fill: 'darkslategray',
                    fontFamily: "ptserif",
                    fontSize: 11,
                });
                var bg = new fabric.Rect({
                    top: opts.label.topOffset,
                    left: opts.label.leftOffset,
                    fill: "rgba(255,250,250,.97)",
                    stroke: "white",
                    strokeWidth: 2.5,
                    rx: 5,
                    ry: 5,
                    width: Math.max(l.width, lp.width + 5) + 5,
                    height: opts.label.height,
                });

                var group = new fabric.Group([pc, bg, l, lp], {
                    top: y + opts.label.topOffset - opts.label.radius,
                    left: x - opts.label.radius,
                });

                labelEntries.push({
                    polyId: poly.id,
                    index: idx,
                    point: p,
                    group: group,
                    bg: bg,
                    pc: pc,
                });
            });
        });

        // Create area polygons and outline segments around the area polygon.
        let areas = [];
        let outlines = [];
        polys.filter((poly) => poly.points.length > 1 && poly.kind === "outline").forEach((poly) => {
            let lastBiome = undefined;
            let currentOutline = [];
            poly.points.forEach((pt) => {
                if ((pt.biome !== lastBiome) && currentOutline.length > 0) {
                    outlines.push(new fabric.Polyline(currentOutline, {
                        stroke: biomeColor(lastBiome),
                        strokeWidth: 4,
                        strokeLineJoin: "round",
                        fill: noFill,
                    }));
                    currentOutline = [currentOutline[currentOutline.length - 1]];
                    lastBiome = pt.biome;
                }
                currentOutline.push({ x: Number(pt.x), y: -Number(pt.y) });
            });
            if (currentOutline.length > 0) {
                // If the last point and first point are close enough, link them up.
                const lastPt = currentOutline[currentOutline.length - 1];
                const firstPt = { x: Number(poly.points[0].x), y: -Number(poly.points[0].y) }

                // Distance of 100 threshold somewhat arbitrary.
                if (distance(firstPt, lastPt) < 100) {
                    currentOutline.push(firstPt);
                }

                outlines.push(new fabric.Polyline(currentOutline, {
                    stroke: biomeColor(lastBiome),
                    strokeWidth: 4,
                    strokeLineJoin: "round",
                    fill: noFill,
                }));
            }

            let pts = poly.points.map((pt) => {
                return { x: Number(pt.x), y: -Number(pt.y) }
            });
            areas.push(new fabric.Polygon(pts, {
                fill: "#FCFBFB",
                stroke: "#A9A9A9",
                strokeWidth: 5.3, // underlaps outline stroke
                strokeLineJoin: "round",
            }));
        });

        // Create track polylines.
        const tracks = polys.filter((poly) => poly.points.length > 1 && poly.kind === "track").map((poly) => {
            let pts = poly.points.map((pt) => {
                return { x: Number(pt.x), y: -Number(pt.y) }
            });

            return new fabric.Polyline(pts, {
                stroke: "slategray",
                strokeWidth: 1,
                strokeLineJoin: "round",
                fill: noFill,
                strokeDashArray: [6, 3],
            });
        });

        // Add a warning circle, for the night spawn danger range
        const nightSpawnRadius = 2800
        const warning = new fabric.Circle({
            radius: nightSpawnRadius,
            stroke: "#FFC0CB",
            fill: noFill,
            left: -nightSpawnRadius,
            top: -nightSpawnRadius,
            strokeWidth: 1,
            strokeDashArray: [5, 7],
            absolutePositioned: true,
        });

        // Place smaller objects atop larger objects
        areas.sort((x, y) => (x.width * x.height < y.width * y.height) ? 1 : -1);

        // Flatten object arrays and add to canvas in batch
        const flatlabels = labelEntries.map((entry) => entry.group);
        canvas.add(...areas, ...outlines, ...tracks, ...flatlabels, warning);
        labelEntriesRef.current = labelEntries;

        applyActiveLabel(canvas, activePointRef.current);

        // Once added to canvas, we can examine object intersections
        // Clip smaller objects out of bigger objects when intersecting
        areas.toReversed().forEach((poly, i, others) => {
            let under = others.slice(i + 1).find((other) => {
                if (other === undefined) return false;

                // rough intersection in fabric.js first
                if (poly.isContainedWithinObject(other, true)) {
                    // fine intersection in polygons.js to confirm
                    return intersect(poly.points, other.points).length > 0;
                };
            });

            if (under === undefined) return;

            poly.fill = noFill;
            poly.absolutePositioned = true;
            poly.inverted = true;
            poly.objectCaching = false;
            under.clipPath = poly;
        });

        // Insert into the polyObjects state.
        // This tracks objects so we can remove them before beginning
        // the next drawing loop (when `polys` changes).
        setPolyObjects([...areas, ...outlines, ...tracks, ...flatlabels, warning]);

        // Rerender
        canvas.requestRenderAll();
    }, [canvas, polys]);

    React.useEffect(() => {
        activePointRef.current = activePoint;
        if (canvas === undefined || activePoint === undefined) return;

        // Remove all existing objects
        // This fixes double (or worse...) drawing
        // objects as things change.
        if (activePointObjectRef.current !== undefined) {
            canvas.remove(activePointObjectRef.current);
        }

        const activeRadius = 3;
        const x = Number(activePoint.x);
        const y = -Number(activePoint.y);

        // Point dot
        let pt = new fabric.Circle({
            radius: activeRadius,
            fill: "lightseagreen",
            left: x - activeRadius,
            top: y - activeRadius,
        });
        canvas.add(pt);
        activePointObjectRef.current = pt;

        applyActiveLabel(canvas, activePoint);

        if (skipNextZoomRef.current) {
            skipNextZoomRef.current = false;
            canvas.requestRenderAll();
        } else {
            // Zoom to active point
            zoomPoint(activePoint, .7);
        }
    }, [canvas, activePoint]);

    React.useEffect(() => {
        if (canvas === undefined) return;

        if (drawObjectsRef.current.length > 0) {
            canvas.remove(...drawObjectsRef.current);
            drawObjectsRef.current = [];
        }
        if (rubberLineRef.current !== undefined) {
            canvas.remove(rubberLineRef.current);
            rubberLineRef.current = undefined;
        }

        if (!drawKind || !drawPoints || drawPoints.length === 0) {
            canvas.requestRenderAll();
            return;
        }

        const stroke = biomeColor(drawBiome);
        const fill = "#FCFBFB";
        const pts = drawPoints.map((pt) => ({ x: Number(pt.x), y: -Number(pt.y) }));
        const created = [];

        if (drawKind === "marker") {
            const pt = pts[0];
            const r = 4;
            created.push(new fabric.Circle({
                radius: r,
                fill: "lightseagreen",
                stroke: "white",
                strokeWidth: 1.5,
                left: pt.x - r,
                top: pt.y - r,
            }));
            const labelText = drawLabel ? drawLabel.trim() : "";
            if (labelText.length > 0) {
                const l = new fabric.Text(labelText, {
                    top: pt.y - 17,
                    left: pt.x + 11,
                    fill: "black",
                    fontFamily: "valheim",
                    fontSize: 20,
                });
                const lp = new fabric.Text(`(${drawPoints[0].x}, ${drawPoints[0].y})`, {
                    top: pt.y + 3,
                    left: pt.x + 11,
                    fill: "darkslategray",
                    fontFamily: "ptserif",
                    fontSize: 11,
                });
                const bg = new fabric.Rect({
                    top: pt.y - 17,
                    left: pt.x + 8,
                    fill: "rgba(255,250,250,.9)",
                    stroke: "lightseagreen",
                    strokeWidth: 2,
                    strokeDashArray: [4, 2],
                    rx: 5,
                    ry: 5,
                    width: Math.max(l.width, lp.width + 5) + 5,
                    height: 34,
                });
                created.push(bg, l, lp);
            }
            canvas.add(...created);
            drawObjectsRef.current = created;
            canvas.requestRenderAll();
            return;
        }

        const isOutline = drawKind === "outline";
        const lineStroke = isOutline ? stroke : "slategray";

        if (isOutline && pts.length >= 3) {
            created.push(new fabric.Polygon(pts, {
                fill: fill,
                opacity: 0.45,
                stroke: noFill,
            }));
        }

        if (pts.length >= 2) {
            created.push(new fabric.Polyline(pts, {
                stroke: lineStroke,
                strokeWidth: isOutline ? 3 : 2,
                strokeLineJoin: "round",
                strokeDashArray: isOutline ? [8, 4] : [6, 3],
                fill: noFill,
            }));
        }

        pts.forEach((pt, idx) => {
            const isCloseTarget = isOutline && idx === 0 && pts.length >= 3;
            const r = isCloseTarget ? 5 : 3.5;
            created.push(new fabric.Circle({
                radius: r,
                fill: isCloseTarget ? "lightseagreen" : lineStroke,
                stroke: "white",
                strokeWidth: 1.5,
                left: pt.x - r,
                top: pt.y - r,
            }));
        });

        const last = pts[pts.length - 1];
        const rubber = new fabric.Line([last.x, last.y, last.x, last.y], {
            stroke: lineStroke,
            strokeWidth: isOutline ? 2 : 1.5,
            strokeDashArray: [4, 4],
            visible: false,
        });

        canvas.add(...created, rubber);
        drawObjectsRef.current = created;
        rubberLineRef.current = rubber;
        canvas.requestRenderAll();
    }, [canvas, drawKind, drawPoints, drawBiome, drawLabel]);

    React.useEffect(() => {
        if (canvas === undefined) return;
        if (pingPoints === undefined || pingPoints.length === 0) return;

        // Remove all existing objects
        // This fixes double (or worse...) drawing
        // objects as things change.
        if (pingObjects !== undefined) {
            canvas.remove(...pingObjects);
        }

        const opacity = 1;
        const pingRadius = 2;
        const circleColors = ["#D14D72", "#FFABAB", "#FCC8D1", "#fcdae0"];

        const pings = pingPoints.toReversed().map((pingPoint, i) => {
            const fade = (opacity - (i * .20));

            let center = new fabric.Circle({
                top: -pingRadius,
                left: -pingRadius,
                radius: pingRadius,
                stroke: "#D80E70",
                fill: "#6B0848",
                strokeWidth: 1,
                absolutePositioned: true,
                opacity: fade
            });

            let rad = pingRadius;
            let radii = circleColors.slice(i).map((color, i) => {
                rad = pingRadius * (i + i + 3);
                return new fabric.Circle({
                    top: -rad,
                    left: -rad,
                    radius: rad,
                    stroke: color,
                    fill: noFill,
                    strokeWidth: 1,
                    absolutePositioned: true,
                    opacity: fade
                });
            });

            return new fabric.Group([center, ...radii], {
                top: -pingPoint.y - rad,
                left: pingPoint.x - rad,
            });
        });
        canvas.add(...pings);
        setPingObjects(pings);

        // Force a single render
        canvas.requestRenderAll();
    }, [canvas, pingPoints]);

    React.useEffect(() => {
        if (canvas === undefined) return;
        if (otherPingPoints === undefined || otherPingPoints.length === 0) return;

        // Remove all existing objects
        // This fixes double (or worse...) drawing
        // objects as things change.
        if (otherPingObjects !== undefined) {
            canvas.remove(...otherPingObjects);
        }

        const opr = 3;
        let groups = otherPingPoints.map(opp => {
            let users = getUser(opp.userId);
            if (users !== undefined && users.length > 0) {
                const user = users[0];
                const x = Number(opp.point.x);
                const y = Number(opp.point.y);

                let otherPingPoint = new fabric.Circle({
                    radius: opr,
                    stroke: "",
                    fill: "purple",
                    absolutePositioned: true,
                });

                let name = new fabric.Text(user.name, {
                    top: -5,
                    left: 10,
                    fill: "black",
                    fontFamily: "valheim",
                    fontSize: 15,
                });

                return new fabric.Group([otherPingPoint, name], {
                    top: -y - opr - 5,
                    left: x - opr,
                });
            };
        });
        canvas.add(...groups);
        setOtherPingObjects(groups);

        // Force a single render
        canvas.requestRenderAll();
    }, [canvas, otherPingPoints]);

    function zoomPoint(point, zm) {
        canvas.setZoom(zm);
        let px = ((canvas.getWidth() / zm / 2) - (Number(point.x))) * zm;
        let py = ((canvas.getHeight() / zm / 2) - (-Number(point.y))) * zm;
        canvas.setViewportTransform([zm, 0, 0, zm, px, py]);
        canvas.requestRenderAll();
    }

    function zoomWheel(ev) {
        let scale = canvas.getZoom();
        let d = (ev.deltaY > 0) ? -.05 : .03;
        let n = scale + d;
        let pt = { x: ev.clientX, y: ev.clientY };

        if (n > 1.5) n = 1.5;
        if (n < 0.1) n = 0.1;

        canvas.zoomToPoint(pt, n);
        canvas.requestRenderAll();
    };

    React.useEffect(() => {
        if (cRef.current) {
            cRef.current.style.cursor = drawKind ? "crosshair" : "grab";
        }
    }, [drawKind]);

    function clientToWorld(ev) {
        const rect = cRef.current.getBoundingClientRect();
        const sx = ev.clientX - rect.left;
        const sy = ev.clientY - rect.top;
        const inv = fabric.util.invertTransform(canvas.viewportTransform);
        return fabric.util.transformPoint(new fabric.Point(sx, sy), inv);
    }

    function findLabelAt(cx, cy) {
        const entries = labelEntriesRef.current;
        for (let i = entries.length - 1; i >= 0; i--) {
            const g = entries[i].group;
            if (cx >= g.left && cx <= g.left + g.width && cy >= g.top && cy <= g.top + g.height) {
                return entries[i];
            }
        }
        const pad = 4 / canvas.getZoom();
        for (let i = entries.length - 1; i >= 0; i--) {
            const g = entries[i].group;
            if (cx >= g.left - pad && cx <= g.left + g.width + pad && cy >= g.top - pad && cy <= g.top + g.height + pad) {
                return entries[i];
            }
        }
        return null;
    }

    function isNearFirstDrawPoint(worldPt) {
        if (drawKind !== "outline" || !drawPoints || drawPoints.length < 3) return false;
        const first = { x: Number(drawPoints[0].x), y: -Number(drawPoints[0].y) };
        return distance(worldPt, first) <= (10 / canvas.getZoom());
    }

    function updateRubberLine(worldPt, snapToFirst) {
        const rubber = rubberLineRef.current;
        if (!rubber) return;
        const target = snapToFirst
            ? { x: Number(drawPoints[0].x), y: -Number(drawPoints[0].y) }
            : worldPt;
        rubber.set({ x2: target.x, y2: target.y, visible: true });
        canvas.requestRenderAll();
    }

    function handleMouseDown(ev) {
        if (ev.button !== 0 || !canvas) return;
        dragRef.current = {
            down: true,
            startX: ev.clientX,
            startY: ev.clientY,
            lastX: ev.clientX,
            lastY: ev.clientY,
            moved: false,
        };
    }

    function handleMouseMove(ev) {
        if (!canvas) return;
        const drag = dragRef.current;

        if (ev.buttons === 1 && drag.down) {
            if (!drag.moved) {
                if (Math.hypot(ev.clientX - drag.startX, ev.clientY - drag.startY) < 4) {
                    return;
                }
                drag.moved = true;
                cRef.current.style.cursor = "grabbing";
                canvas.relativePan({ x: ev.clientX - drag.startX, y: ev.clientY - drag.startY });
                drag.lastX = ev.clientX;
                drag.lastY = ev.clientY;
                canvas.requestRenderAll();
                return;
            }
            const dx = ev.clientX - drag.lastX;
            const dy = ev.clientY - drag.lastY;
            drag.lastX = ev.clientX;
            drag.lastY = ev.clientY;
            canvas.relativePan({ x: dx, y: dy });
            canvas.requestRenderAll();
            return;
        }

        if (ev.buttons === 0 && drag.down) {
            drag.down = false;
        }
        if (ev.buttons !== 0) return;

        const pt = clientToWorld(ev);
        if (drawKind) {
            const closing = isNearFirstDrawPoint(pt);
            cRef.current.style.cursor = closing ? "pointer" : "crosshair";
            updateRubberLine(pt, closing);
        } else {
            cRef.current.style.cursor = findLabelAt(pt.x, pt.y) ? "pointer" : "grab";
        }
    }

    function handleMouseUp(ev) {
        if (ev.button !== 0 || !canvas) return;
        const drag = dragRef.current;
        if (!drag.down) return;
        const wasDrag = drag.moved;
        drag.down = false;

        const pt = clientToWorld(ev);
        if (wasDrag) {
            if (drawKind) {
                const closing = isNearFirstDrawPoint(pt);
                cRef.current.style.cursor = closing ? "pointer" : "crosshair";
            } else {
                cRef.current.style.cursor = findLabelAt(pt.x, pt.y) ? "pointer" : "grab";
            }
            return;
        }

        if (drawKind) {
            if (isNearFirstDrawPoint(pt)) {
                if (onFinishDraw) onFinishDraw();
                return;
            }
            const wx = Math.max(-10000, Math.min(10000, Math.round(pt.x)));
            const wy = Math.max(-10000, Math.min(10000, Math.round(-pt.y)));
            if (onAddDrawPoint) onAddDrawPoint(wx, wy);
            return;
        }

        const hit = findLabelAt(pt.x, pt.y);
        if (hit) {
            applyActiveLabel(canvas, hit);
            canvas.requestRenderAll();
            if (onSelectPoint) {
                skipNextZoomRef.current = true;
                onSelectPoint(hit.polyId, hit.index, hit.point);
            }
        }
    }

    function handleDoubleClick(ev) {
        if (!canvas || drawKind || !onEditPoint) return;
        const pt = clientToWorld(ev);
        const hit = findLabelAt(pt.x, pt.y);
        if (hit) {
            applyActiveLabel(canvas, hit);
            canvas.requestRenderAll();
            skipNextZoomRef.current = true;
            onEditPoint(hit.polyId, hit.index, hit.point);
        }
    }

    function handleMouseLeave() {
        if (rubberLineRef.current && rubberLineRef.current.visible) {
            rubberLineRef.current.set({ visible: false });
            canvas.requestRenderAll();
        }
    }

    function saveImage() {
        const link = document.createElement("a");
        link.href = canvas.toDataURL({
            multiplier: 4,
        });
        link.download = "world.png";
        link.click();
        link.remove();
    }

    return (
        <div>
            <canvas
                ref={cRef}
                id="map"
                onMouseDown={handleMouseDown}
                onMouseMove={handleMouseMove}
                onMouseUp={handleMouseUp}
                onDoubleClick={handleDoubleClick}
                onMouseLeave={handleMouseLeave}
                onWheel={zoomWheel}
            />
            <img id="image" src="images/image.svg" onClick={saveImage} />
            <div id="debug">count: {canvas && canvas.size()}</div>
        </div>
    )
}
