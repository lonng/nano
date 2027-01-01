import type { APIRoute } from 'astro';
import { getSkills, type SkillMeta } from '../../lib/skills';

export async function getStaticPaths() {
  return getSkills().map((skill) => ({
    params: { name: skill.name },
    props: { skill },
  }));
}

export const GET: APIRoute = ({ props }) => {
  const skill = props.skill as SkillMeta;
  return new Response(skill.rawContent, {
    headers: { 'Content-Type': 'text/markdown; charset=utf-8' },
  });
};
