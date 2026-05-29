# Enable the set-hostname-imds service. This will set the hostname
# based on IMDS in place of cloud-init
. /.kconfig
. /.profile
set -xe

echo "Starting Config scripts $(date)"

# Ensure DNS resolution works during build 
# echo "Configuring DNS resolution"


groupadd -g 814 tpm
useradd -m llm
usermod -aG docker llm 
usermod -aG tpm llm

# Otel setup
rpm -ivh /home/llm/otel.rpm
rm -f /home/llm/otel.rpm
systemctl enable otel.service
# Disabled system otel to allow for custom config otel.service
systemctl disable otelcol-contrib.service
### Set up application as service to ensure it runs on boot

#Set up falco events logging
mkdir /var/log/falco/
touch /var/log/falco/events.txt
chmod 644 /var/log/falco/events.txt

echo "Configuring Startup Services"
systemctl enable docker.service
systemctl enable download-model.service
systemctl enable docker-tmpfs-mount.service
systemctl enable mount-instance-store.service
systemctl enable docker-compose.service
# systemctl enable falco.service
### Backend setup

### Frontend setup

echo "Finishing Config script $(date)"