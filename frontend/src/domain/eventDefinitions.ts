import type {IconDefinition} from '@fortawesome/fontawesome-svg-core';
import {
  faBolt, faCommentDots, faHeart, faMoneyBillWave, faPhotoFilm, faRightToBracket, faShareNodes, faStar, faTerminal, faUserPlus,
} from '@fortawesome/free-solid-svg-icons';
import type {AudienceType, TriggerType} from '../types';

export type AudienceDefinition = {
  id: AudienceType;
  label: string;
};

export type TriggerDefinition = {
  id: TriggerType;
  label: string;
  editorLabel: string;
  icon?: IconDefinition;
};

export const audienceDefinitions: AudienceDefinition[] = [
  {id: 'everyone', label: 'Any viewer'},
  {id: 'follower', label: 'Followers'},
  {id: 'subscriber', label: 'Subscribers'},
  {id: 'moderator', label: 'Moderators'},
  {id: 'top-gifter', label: 'Current top gifters'},
  {id: 'specific-user', label: 'One username'},
];

export const triggerDefinitions: TriggerDefinition[] = [
  {id: 'join', label: 'Viewer entered', editorLabel: 'A viewer enters the LIVE', icon: faRightToBracket},
  {id: 'first-activity', label: 'First activity', editorLabel: 'A viewer becomes active for the first time', icon: faBolt},
  {id: 'share', label: 'LIVE shared', editorLabel: 'A viewer shares the LIVE', icon: faShareNodes},
  {id: 'follow', label: 'New follower', editorLabel: 'A viewer follows the account', icon: faUserPlus},
  {id: 'subscribe', label: 'New subscriber', editorLabel: 'A viewer subscribes', icon: faStar},
  {id: 'likes', label: 'Like threshold', editorLabel: 'A Like threshold is reached', icon: faHeart},
  {id: 'chat', label: 'Chat message', editorLabel: 'Any chat message arrives', icon: faCommentDots},
  {id: 'command', label: 'Chat command', editorLabel: 'A configured chat command arrives', icon: faTerminal},
  {id: 'gift-minimum', label: 'Minimum-value gift', editorLabel: 'A gift meets the minimum coin value'},
  {id: 'gift-specific', label: 'Selected gift', editorLabel: 'A selected gift is received'},
  {id: 'subscriber-emote', label: 'Subscriber emote', editorLabel: 'A subscriber emote is received'},
  {id: 'fan-sticker', label: 'Fan-club sticker', editorLabel: 'A fan-club sticker is received'},
  {id: 'saweria-donation', label: 'Saweria donation', editorLabel: 'A Saweria donation matches an amount', icon: faMoneyBillWave},
  {id: 'saweria-mediashare', label: 'Saweria MediaShare', editorLabel: 'A Saweria MediaShare matches an amount', icon: faPhotoFilm},
];

export const audienceLabels = Object.fromEntries(
  audienceDefinitions.map(({id, label}) => [id, label]),
) as Record<AudienceType, string>;

export const triggerLabels = Object.fromEntries(
  triggerDefinitions.map(({id, label}) => [id, label]),
) as Record<TriggerType, string>;

export const triggerIcons = triggerDefinitions.reduce<Partial<Record<TriggerType, IconDefinition>>>((icons, definition) => {
  if (definition.icon) icons[definition.id] = definition.icon;
  return icons;
}, {});
