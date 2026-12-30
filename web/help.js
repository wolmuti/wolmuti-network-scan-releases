// Guide and videos: the same page in every Wolmuti program.
import { t, getLang, languages } from './i18n.js';
import { h, icon, download } from './util.js';
import { openURL } from './actions.js';

// Videos on YouTube, by language: { it: [['title', 'https://...'], ...] }.
// The first one is the main video. Until they exist the space stays reserved.
const videos = {};
const manual = (l) => `manuals/Manual-${l}.pdf`;

export function view() {
  const l = videos[getLang()] || [], q = (a, b) => [h('h3', {}, a), h('p', {}, b)];
  const main = l[0] ? h('button.video', { onclick: () => openURL(l[0][1]) }, h('span.play'), l[0][0], h('small', {}, t('help.it_opens_from_youtube_only_when')))
    : h('div.video', {}, t('help.video_coming_soon'), h('small', {}, 'Wolmuti Network Scan'));
  return h('section.page', {}, h('div.pagehead', {}, h('h1', {}, t('app.guide_and_videos'))),
    h('div.two', {}, h('div', {}, main), h('div', {},
      h('div.panel', {}, h('h2', {}, t('help.complete_manual')), h('p.muted', {}, t('help.it_is_inside_the_program_it')),
        h('button.primary', { onclick: () => download(manual(getLang())) }, icon('down'), t('help.open_the_manual_pdf')),
        h('p', { style: { margin: '14px 0 0' } }, t('help.other_languages'), Object.entries(languages).filter(([k]) => k !== getLang()).map(([k, n], i) => [i > 0 && ', ', h('button.link', { onclick: () => download(manual(k)) }, n)]))),
      h('div.panel', {}, h('h2', {}, t('help.more_videos')), l.length > 1 ? l.slice(1).map(([n, u]) => h('p', {}, h('button.link', { onclick: () => openURL(u) }, n))) : h('p.muted', { style: { margin: 0 } }, t('help.you_will_find_them_here_and'))))),
    h('div.panel', { style: { marginTop: '16px' } }, h('h2', {}, t('help.frequent_questions')),
      q(t('help.why_is_the_mac_of_some'), t('help.a_mac_is_visible_only_inside')),
      q(t('help.i_do_not_see_the_saved'), t('help.the_program_always_starts_with_an')),
      q(t('help.a_device_has_another_ip_class'), t('help.open_tools_network_listening_the_complete')),
      q(t('help.what_is_a_private_mac'), t('help.phones_and_virtual_machines_often_use')),
      q(t('help.wake_on_lan_does_not_turn'), t('help.enable_it_in_the_bios_and')),
      q(t('help.can_i_scan_any_network'), t('help.only_networks_you_own_or_are'))));
}
