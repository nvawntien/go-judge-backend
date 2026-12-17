"""Temporary, separate fault-injection tables inside the owned node netns only."""
import ipaddress,re

def drop_rule(table,source,target,port,priority):
    assert re.fullmatch('m014_[a-z_]+',table)
    source=str(ipaddress.IPv4Address(source));target=str(ipaddress.IPv4Address(target))
    assert type(port)==int and 0<port<65536 and type(priority)==int
    return (f'table inet {table} {{\n'
            f' chain forward {{\n'
            f'  type filter hook forward priority {priority}; policy accept;\n'
            f'  ip saddr {source} ip daddr {target} tcp dport {port} drop;\n'
            f' }}\n'
            f'}}\n')
