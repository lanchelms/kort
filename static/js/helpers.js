const biomeColors = {
    "meadows": "yellowgreen",
    "forest": "forestgreen",
    "swamp": "peru",
    "mountain": "silver",
    "ocean": "steelblue",
    "plains": "khaki",
    "mistlands": "orchid",
    "north": "lightsteelblue",
    "ashlands": "crimson",
    undefined: "slategray",
};

const defaultAreaFill = "#FCFBFB";

const biomeFillColors = {
    "meadows": "#E9F4D2",
    "forest": "#CEE5CE",
    "swamp": "#F0DEC9",
    "mountain": "#E4E4E4",
    "ocean": "#E5F3FF",
    "plains": "#FAF3C8",
    "mistlands": "#F5DCF4",
    "north": "#DCE3ED",
    "ashlands": "#F8D0D8",
};

function biomeColor(name) {
    return biomeColors[name] || biomeColors[undefined];
};

function areaFillColor(points) {
    if (!points || points.length === 0) return defaultAreaFill;
    const first = points[0].biome || "";
    if (!first || !biomeFillColors[first]) return defaultAreaFill;
    return points.every((pt) => (pt.biome || "") === first) ? biomeFillColors[first] : defaultAreaFill;
};

function distance(p1, p2) {
    const xD = Math.abs(p1.x - p2.x);
    const yD = Math.abs(p1.y - p2.y);
    return Math.sqrt(xD * xD + yD * yD);
}
