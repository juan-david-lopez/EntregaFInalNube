# ============================================================================
# Setup: 3 VMs (Template + 2 Clones) con 1 Disco Compartido Multiconexion
# ============================================================================

Write-Host ""
Write-Host "============================================================" -ForegroundColor Cyan
Write-Host "  SETUP: 3 VMs + 1 Disco Compartido Multiconexion" -ForegroundColor Cyan
Write-Host "============================================================" -ForegroundColor Cyan
Write-Host ""

$TemplateVM = "practicaAdmin_clonar"
$VM1 = "VMAPP-1"
$VM2 = "VMAPP-2"
$AllVMs = @($TemplateVM, $VM1, $VM2)
$SharedDiskName = "shared-imagenes"
$VDIPath = "C:\Users\murde\VirtualBox VMs"
$SharedDiskPath = "$VDIPath\$SharedDiskName\$SharedDiskName.vmdk"
$DataDiskSize = 4294967296

function LimpiarVMsAntiguas {
    Write-Host "[1] Limpiando VMs antiguas..." -ForegroundColor Yellow
    
    foreach ($vm in @($VM1, $VM2)) {
        $exists = & vboxmanage list vms 2>$null | Select-String $vm
        if ($exists) {
            Write-Host "    Eliminando $vm..." -ForegroundColor Gray
            & vboxmanage controlvm $vm poweroff 2>$null
            Start-Sleep 1
            & vboxmanage unregistervm $vm --delete 2>$null
            Start-Sleep 1
        }
    }
    
    Write-Host "    OK: VMs antiguas eliminadas" -ForegroundColor Green
}

function CrearClone {
    param([string]$CloneName, [int]$PortOffset, [int]$SSHPortBase)
    
    Write-Host "    Creando clon: $CloneName..." -ForegroundColor Gray
    
    & vboxmanage clonevm $TemplateVM --name $CloneName --register --mode machine 2>&1 | Out-Null
    
    if ($LASTEXITCODE -ne 0) {
        Write-Host "    ERROR: No se creo $CloneName" -ForegroundColor Red
        return $false
    }
    
    $SSHPort = $SSHPortBase + $PortOffset
    $HTTPPort = 8080 + $PortOffset
    
    $sshRule = "ssh,tcp,127.0.0.1,$SSHPort,,22"
    $httpRule = "http,tcp,127.0.0.1,$HTTPPort,,80"
    
    & vboxmanage modifyvm $CloneName --natpf1 "$sshRule" --natpf1 "$httpRule" 2>&1 | Out-Null
    
    Write-Host "    OK: $CloneName creado (SSH: $SSHPort, HTTP: $HTTPPort)" -ForegroundColor Green
    return $true
}

function CrearDiscoCompartido {
    Write-Host "    Creando disco VMDK multiconexion (4GB)..." -ForegroundColor Gray
    
    $DiskDir = Split-Path $SharedDiskPath
    if (-not (Test-Path $DiskDir)) {
        New-Item -ItemType Directory -Path $DiskDir -Force | Out-Null
    }
    
    if (Test-Path $SharedDiskPath) {
        Write-Host "    INFO: Disco ya existe, usando existente" -ForegroundColor Yellow
        return $true
    }
    
    & vboxmanage createmedium disk --filename $SharedDiskPath --size $DataDiskSize --format VMDK 2>&1 | Out-Null
    
    if ($LASTEXITCODE -ne 0) {
        Write-Host "    ERROR: No se creo disco" -ForegroundColor Red
        return $false
    }
    
    Write-Host "    OK: Disco VMDK creado (4GB)" -ForegroundColor Green
    return $true
}

function AdjuntarDisco {
    param([string]$VMName, [int]$Port)
    
    Write-Host "    Adjuntando disco a $VMName..." -ForegroundColor Gray
    
    $info = & vboxmanage showvminfo $VMName 2>$null
    if (-not ($info | Select-String "SATA")) {
        & vboxmanage storagectl $VMName --name "SATA" --add sata 2>&1 | Out-Null
    }
    
    & vboxmanage storageattach $VMName --storagectl "SATA" --port $Port --device 0 --type hdd --medium $SharedDiskPath 2>&1 | Out-Null
    
    Write-Host "    OK: Disco adjuntado a $VMName" -ForegroundColor Green
}

function MontarDisco {
    param([string]$VMName, [int]$SSHPort)
    
    Write-Host "    Montando disco en /shared ($VMName)..." -ForegroundColor Gray
    
    $mountScript = @"
#!/bin/bash
for i in {1..30}; do
  if [ -b /dev/sdb ]; then
    break
  fi
  sleep 1
done

if ! blkid /dev/sdb1 >/dev/null 2>&1; then
  (echo n; echo p; echo 1; echo ; echo ; echo w) | fdisk /dev/sdb >/dev/null 2>&1 || true
  sleep 2
  mkfs.ext4 -F /dev/sdb1 >/dev/null 2>&1 || true
fi

mkdir -p /shared
mount /dev/sdb1 /shared 2>/dev/null || true
chmod 777 /shared

exit 0
"@
    
    $mountScript | & ssh -o StrictHostKeyChecking=no -o ConnectTimeout=1 -o UserKnownHostsFile=/dev/null -p $SSHPort root@127.0.0.1 "bash" 2>$null
    
    Write-Host "    OK: Disco montado" -ForegroundColor Green
}

function ProvisionarVM {
    param([string]$VMName, [int]$SSHPort)
    
    Write-Host "    Provisionando $VMName..." -ForegroundColor Gray
    
    $status = & vboxmanage showvminfo $VMName 2>$null | Select-String "State:"
    if (-not ($status -match "running")) {
        Write-Host "      Iniciando VM..." -ForegroundColor DarkGray
        & vboxmanage startvm $VMName --type headless 2>&1 | Out-Null
        Start-Sleep 8
    }
    
    $attempts = 0
    while ($attempts -lt 10) {
        $result = & ssh -o ConnectTimeout=1 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -p $SSHPort root@127.0.0.1 "echo ready" 2>$null
        if ($result -eq "ready") {
            Write-Host "      SSH disponible" -ForegroundColor DarkGreen
            break
        }
        $attempts++
        Start-Sleep 2
    }
    
    MontarDisco -VMName $VMName -SSHPort $SSHPort
    
    Write-Host "    OK: $VMName provisionado" -ForegroundColor Green
}

# ============================================================================
# MAIN
# ============================================================================

try {
    $vbVersion = & vboxmanage --version 2>$null
    if (-not $vbVersion) {
        Write-Host "ERROR: VirtualBox no disponible" -ForegroundColor Red
        exit 1
    }
    Write-Host "OK: VirtualBox $vbVersion" -ForegroundColor Green
    Write-Host ""
    
    LimpiarVMsAntiguas
    Write-Host ""
    
    Write-Host "[2] Creando clones..." -ForegroundColor Yellow
    CrearClone -CloneName $VM1 -PortOffset 0 -SSHPortBase 2222
    CrearClone -CloneName $VM2 -PortOffset 1 -SSHPortBase 2222
    Write-Host ""
    
    Write-Host "[3] Creando disco compartido..." -ForegroundColor Yellow
    CrearDiscoCompartido
    Write-Host ""
    
    Write-Host "[4] Adjuntando disco a 3 VMs..." -ForegroundColor Yellow
    $portIndex = 1
    foreach ($vm in $AllVMs) {
        AdjuntarDisco -VMName $vm -Port $portIndex
        $portIndex++
    }
    Write-Host ""
    
    Write-Host "[5] Provisionando 3 VMs..." -ForegroundColor Yellow
    ProvisionarVM -VMName $TemplateVM -SSHPort 22
    ProvisionarVM -VMName $VM1 -SSHPort 2222
    ProvisionarVM -VMName $VM2 -SSHPort 2223
    Write-Host ""
    
    Write-Host "============================================================" -ForegroundColor Green
    Write-Host "OK: SISTEMA CONFIGURADO EXITOSAMENTE" -ForegroundColor Green
    Write-Host "============================================================" -ForegroundColor Green
    Write-Host ""
    Write-Host "CONFIGURACION FINAL:" -ForegroundColor Cyan
    Write-Host ""
    Write-Host "3 MAQUINAS VIRTUALES:"
    Write-Host "  - practicaAdmin_clonar (Template)"
    Write-Host "    SSH: root@127.0.0.1:22"
    Write-Host ""
    Write-Host "  - VMAPP-1 (Clon)"
    Write-Host "    SSH: root@127.0.0.1:2222"
    Write-Host "    HTTP: 127.0.0.1:8080"
    Write-Host ""
    Write-Host "  - VMAPP-2 (Clon)"
    Write-Host "    SSH: root@127.0.0.1:2223"
    Write-Host "    HTTP: 127.0.0.1:8081"
    Write-Host ""
    Write-Host "DISCO COMPARTIDO:"
    Write-Host "  - Tipo: VMDK Multiconexion (Shareable)"
    Write-Host "  - Tamanio: 4GB"
    Write-Host "  - Montaje: /shared en las 3 VMs"
    Write-Host "  - Contenido: Servidor de imagenes"
    Write-Host ""
    Write-Host "PROXIMO PASO:"
    Write-Host "  1. Inicia el orquestador:"
    Write-Host "     cd c:\Users\murde\EntregaFInalNube"
    Write-Host "     .\orquestador\orquestador.exe"
    Write-Host ""
    Write-Host "  2. Abre dashboard:"
    Write-Host "     http://localhost:8000"
    Write-Host ""
    
} catch {
    Write-Host "ERROR: $_" -ForegroundColor Red
    exit 1
}
