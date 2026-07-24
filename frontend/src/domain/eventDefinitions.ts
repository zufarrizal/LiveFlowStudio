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
  {id: 'top-gifter', label: 'Top gifters'},
  {id: 'specific-user', label: 'Specific username'},
];

export const triggerDefinitions: TriggerDefinition[] = [
  {id: 'join', label: 'Join', editorLabel: 'Join', icon: faRightToBracket},
  {id: 'first-activity', label: 'First activity', editorLabel: 'First activity', icon: faBolt},
  {id: 'share', label: 'Share', editorLabel: 'Share', icon: faShareNodes},
  {id: 'follow', label: 'Follow', editorLabel: 'Follow', icon: faUserPlus},
  {id: 'subscribe', label: 'Subscribe', editorLabel: 'Subscribe', icon: faStar},
  {id: 'likes', label: 'Likes', editorLabel: 'Likes', icon: faHeart},
  {id: 'chat', label: 'Chat', editorLabel: 'Chat', icon: faCommentDots},
  {id: 'command', label: 'Chat command', editorLabel: 'Chat command', icon: faTerminal},
  {id: 'gift-minimum', label: 'Minimum gift coins', editorLabel: 'Minimum gift coins'},
  {id: 'gift-specific', label: 'Specific gift', editorLabel: 'Specific gift'},
  {id: 'subscriber-emote', label: 'Subscriber emote', editorLabel: 'Subscriber emote'},
  {id: 'fan-sticker', label: 'Fan club sticker', editorLabel: 'Fan club sticker'},
  {id: 'saweria', label: 'Saweria', editorLabel: 'Saweria', icon: faMoneyBillWave},
  {id: 'saweria-donation', label: 'Saweria Alert', editorLabel: 'Saweria Alert', icon: faMoneyBillWave},
  {id: 'saweria-mediashare', label: 'Saweria MediaShare', editorLabel: 'Saweria MediaShare', icon: faPhotoFilm},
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
