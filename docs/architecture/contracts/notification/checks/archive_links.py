"""Rebase relative Markdown links after an official archive move; no archive action occurs here."""
import os,re
from pathlib import Path

def relocated(text,old_file,new_file,old_change,new_change):
    def link(match):
        value=match[1]
        if '://' in value or value.startswith(('mailto:','#')):return match[0]
        filename,mark,anchor=value.partition('#')
        target=(old_file.parent/filename).resolve()
        if target.is_relative_to(old_change.resolve()):target=new_change/target.relative_to(old_change.resolve())
        updated=os.path.relpath(target,new_file.parent)
        return ']('+updated+(mark+anchor if mark else '')+')'
    return re.sub(r'\]\(([^)]+)\)',link,text)

def repair_moved_links(old_change,new_change):
    for file in new_change.rglob('*.md'):
        old=old_change/file.relative_to(new_change)
        file.write_text(relocated(file.read_text(),old,file,old_change,new_change))
