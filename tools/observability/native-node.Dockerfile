ARG TOOL_IMAGE
FROM rancher/k3s@sha256:8262ca99a558dca0c0437443421986480b2359f9118f2371359f88a41514522f AS k3s
FROM ${TOOL_IMAGE}
USER 0
COPY --from=k3s /bin/k3s /bin/k3s
COPY --from=k3s /bin/cni /bin/cni
COPY --from=k3s /bin/aux /bin/aux
COPY --from=k3s /bin/busybox /bin/busybox
COPY --from=k3s /bin/containerd-shim-runc-v2 /bin/containerd-shim-runc-v2
COPY --from=k3s /bin/runc /bin/runc
COPY --from=k3s /bin/conntrack /bin/conntrack
COPY --from=k3s /bin/ethtool /bin/ethtool
COPY --from=k3s /bin/ip /bin/ip
COPY --from=k3s /bin/ipset /bin/ipset
RUN for tool in containerd ctr crictl kubectl; do ln -s k3s /bin/$tool; done
RUN for tool in host-local bridge flannel loopback portmap bandwidth firewall tuning; do ln -s cni /bin/$tool; done
ENV PATH=/var/lib/rancher/k3s/data/cni:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/bin/aux
ENV CRI_CONFIG_FILE=/var/lib/rancher/k3s/agent/etc/crictl.yaml
VOLUME ["/var/lib/rancher/k3s"]
ENTRYPOINT ["/bin/k3s"]
CMD ["server"]
