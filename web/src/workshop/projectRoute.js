import { projects } from '../../../internal/curriculum/foundation.json'

const icons = ['Monitor', 'Collection', 'Coin', 'User', 'Checked', 'TrendCharts', 'Connection', 'Flag']
const tones = ['mint', 'sand', 'lilac', 'peach']

export const projectStages = projects.map((project, index) => ({
  id: index + 1,
  name: project.name,
  result: project.story,
  icon: icons[index % icons.length],
  tone: tones[index % tones.length]
}))
