// Data shared by the views.
export const app = { state: null, hosts: new Map(), devices: new Map(), scan: null, views: {}, go: null, redraw: null };
export const settings = () => app.state.settings;
export const hostID = (x) => x.mac || 'ip:' + x.ip;
export const deviceOf = (x) => app.devices.get(hostID(x));
// the icon chosen for the device, for its vendor, or published by the device
export const iconOf = (x) => { const d = deviceOf(x) || x, s = settings(); return d.customIcon || s.vendorIcons?.[x.vendor?.trim()] || (s.noIcons ? '' : x.icon || d.icon); };
export const displayName = (x) => deviceOf(x)?.customName || x.customName || (x.name || '').replace(/\.(local|lan|home|fritz\.box)$/i, '');
