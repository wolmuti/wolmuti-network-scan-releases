// Data shared by the views.
export const app = { state: null, hosts: new Map(), devices: new Map(), scan: null, views: {}, go: null, redraw: null };
export const settings = () => app.state.settings;
export const hostID = (x) => x.mac || 'ip:' + x.ip;
export const deviceOf = (x) => app.devices.get(hostID(x));
export const displayName = (x) => deviceOf(x)?.customName || x.customName || (x.name || '').replace(/\.(local|lan|home|fritz\.box)$/i, '');
