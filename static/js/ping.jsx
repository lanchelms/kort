const Ping = ({ setActivePoint, setPingPoints, headers, authenticatedFetch }) => {
    async function handlePingSubmit(e) {
        e.preventDefault();

        const data = new FormData(e.target);
        const x = Number(data.get("px"));
        const y = Number(data.get("py"));

        const point = {
            x: x,
            y: y,
        };
        const response = await authenticatedFetch("/ping", { method: "PUT", headers, body: JSON.stringify([point]) }).catch(() => null);
        if (!response || !response.ok) return;

        setActivePoint(point);
        setPingPoints(previous => [
            ...previous.slice(-4),
            point
        ]);
    }

    return (
        <div id="ping">
            <form id="pingform" onSubmit={handlePingSubmit}>
                <label htmlFor="px">x</label><input id="px" name="px" type="number" min="-10000" max="10000" required />
                <label htmlFor="py">y</label><input id="py" name="py" type="number" min="-10000" max="10000" required />
                <input type="submit" hidden />
            </form>
        </div>
    );
}
